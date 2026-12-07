package cloud

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ErrAssistCloudUnavailable means no active, lifecycle-acknowledged
// AgentGateway is available for assist code registration.
var ErrAssistCloudUnavailable = errors.New("Cloud assist registration is unavailable")

// ErrAssistRegistrationRejected means the connected Edge explicitly rejected
// the assist code registration or cancellation.
var ErrAssistRegistrationRejected = errors.New("Cloud Edge rejected assist code registration")

// ErrAssistRegistrationTimeout means the connected Edge did not answer a
// bounded assist code request in time.
var ErrAssistRegistrationTimeout = errors.New("Cloud assist registration timed out")

// ErrAssistRegistrationDisconnected means the AgentGateway connection ended
// while an assist code request was in flight.
var ErrAssistRegistrationDisconnected = errors.New("Cloud assist registration connection closed")

const defaultAssistRegistrationTimeout = 5 * time.Second

// AssistRegistrationError is a typed Edge rejection.
type AssistRegistrationError struct {
	Code    string
	Message string
}

func (err *AssistRegistrationError) Error() string {
	code := strings.TrimSpace(err.Code)
	message := strings.TrimSpace(err.Message)
	switch {
	case code == "" && message == "":
		return ErrAssistRegistrationRejected.Error()
	case message == "":
		return fmt.Sprintf("%s: %s", ErrAssistRegistrationRejected.Error(), code)
	case code == "":
		return fmt.Sprintf("%s: %s", ErrAssistRegistrationRejected.Error(), message)
	default:
		return fmt.Sprintf("%s: %s: %s", ErrAssistRegistrationRejected.Error(), code, message)
	}
}

// Unwrap lets errors.Is classify every Edge rejection as
// ErrAssistRegistrationRejected while preserving code and message.
func (err *AssistRegistrationError) Unwrap() error { return ErrAssistRegistrationRejected }

type assistResult struct {
	result *cloudv1.EdgeAssistCodeResult
	err    error
}

type assistEventSender func(context.Context, *cloudv1.AgentEvent) error

// assistBridge owns the currently connected AgentGateway assist request table.
// It never holds its lock while sending to the serialized AgentGateway writer
// or while waiting for an Edge response.
type assistBridge struct {
	mu           sync.Mutex
	connectionID string
	send         assistEventSender
	pending      map[string]chan assistResult
}

func (bridge *assistBridge) install(connectionID string, send assistEventSender) {
	if bridge == nil || send == nil {
		return
	}
	bridge.mu.Lock()
	bridge.connectionID = connectionID
	bridge.send = send
	bridge.mu.Unlock()
}

func (bridge *assistBridge) clear(connectionID string) {
	if bridge == nil {
		return
	}
	bridge.mu.Lock()
	if bridge.connectionID != connectionID {
		bridge.mu.Unlock()
		return
	}
	bridge.connectionID = ""
	bridge.send = nil
	pending := bridge.pending
	bridge.pending = nil
	bridge.mu.Unlock()
	for _, waiter := range pending {
		deliverAssistResult(waiter, assistResult{err: ErrAssistRegistrationDisconnected})
	}
}

func (bridge *assistBridge) begin(correlationID string) (assistEventSender, chan assistResult, error) {
	if bridge == nil {
		return nil, nil, ErrAssistCloudUnavailable
	}
	bridge.mu.Lock()
	defer bridge.mu.Unlock()
	if bridge.send == nil {
		return nil, nil, ErrAssistCloudUnavailable
	}
	if bridge.pending == nil {
		bridge.pending = make(map[string]chan assistResult)
	}
	waiter := make(chan assistResult, 1)
	bridge.pending[correlationID] = waiter
	return bridge.send, waiter, nil
}

func (bridge *assistBridge) abandon(correlationID string, waiter chan assistResult) {
	if bridge == nil {
		return
	}
	bridge.mu.Lock()
	if bridge.pending[correlationID] == waiter {
		delete(bridge.pending, correlationID)
	}
	bridge.mu.Unlock()
}

func (bridge *assistBridge) deliver(result *cloudv1.EdgeAssistCodeResult) {
	if bridge == nil || result == nil {
		return
	}
	correlationID := strings.TrimSpace(result.GetCorrelationId())
	if correlationID == "" {
		return
	}
	bridge.mu.Lock()
	waiter := bridge.pending[correlationID]
	if waiter != nil {
		delete(bridge.pending, correlationID)
	}
	bridge.mu.Unlock()
	deliverAssistResult(waiter, assistResult{result: result})
}

func (bridge *assistBridge) pendingCount() int {
	if bridge == nil {
		return 0
	}
	bridge.mu.Lock()
	defer bridge.mu.Unlock()
	return len(bridge.pending)
}

func deliverAssistResult(waiter chan assistResult, result assistResult) {
	if waiter == nil {
		return
	}
	select {
	case waiter <- result:
	default:
	}
}

// installAssistTransport exposes the already-serialized AgentGateway writer to
// assist code requests while this connection is ready.
func (runtime *Runtime) installAssistTransport(connectionID string, outbound chan *cloudv1.AgentEvent) {
	if runtime == nil || outbound == nil {
		return
	}
	runtime.assist.install(connectionID, func(ctx context.Context, event *cloudv1.AgentEvent) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case outbound <- event:
			return nil
		}
	})
}

func (runtime *Runtime) clearAssistTransport(connectionID string) {
	if runtime == nil {
		return
	}
	runtime.assist.clear(connectionID)
}

func (runtime *Runtime) deliverAssistResult(result *cloudv1.EdgeAssistCodeResult) {
	if runtime == nil {
		return
	}
	runtime.assist.deliver(result)
}

// RegisterAssistCode publishes one host assistance code over the authenticated
// AgentGateway stream and waits for the Edge acknowledgement.
func (runtime *Runtime) RegisterAssistCode(ctx context.Context, code string, expiresAt time.Time) error {
	if runtime == nil {
		return ErrAssistCloudUnavailable
	}
	raw, err := remoteauth.NormalizeAssistCode(code)
	if err != nil {
		return &AssistRegistrationError{Code: "ASSIST_CODE_INVALID", Message: "assist code is not nine digits"}
	}
	if expiresAt.IsZero() || !expiresAt.After(runtime.now()) {
		return &AssistRegistrationError{Code: "ASSIST_CODE_EXPIRED", Message: "assist code expiry is not in the future"}
	}
	return runtime.requestAssist(ctx, func(correlationID string) *cloudv1.AgentEvent {
		return &cloudv1.AgentEvent{Payload: &cloudv1.AgentEvent_AssistCodeRegister{AssistCodeRegister: &cloudv1.AgentAssistCodeRegister{
			CorrelationId: correlationID, AssistCode: raw, ExpiresAt: timestamppb.New(expiresAt.UTC()),
		}}}
	})
}

// CancelAssistCode removes one previously registered code over the
// authenticated AgentGateway stream and waits for the Edge acknowledgement.
func (runtime *Runtime) CancelAssistCode(ctx context.Context, code string) error {
	if runtime == nil {
		return ErrAssistCloudUnavailable
	}
	raw, err := remoteauth.NormalizeAssistCode(code)
	if err != nil {
		return &AssistRegistrationError{Code: "ASSIST_CODE_INVALID", Message: "assist code is not nine digits"}
	}
	return runtime.requestAssist(ctx, func(correlationID string) *cloudv1.AgentEvent {
		return &cloudv1.AgentEvent{Payload: &cloudv1.AgentEvent_AssistCodeCancel{AssistCodeCancel: &cloudv1.AgentAssistCodeCancel{
			CorrelationId: correlationID, AssistCode: raw,
		}}}
	})
}

func (runtime *Runtime) requestAssist(ctx context.Context, build func(string) *cloudv1.AgentEvent) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if !runtime.cloudActive() {
		return ErrAssistCloudUnavailable
	}
	timeout := runtime.config.AssistRegistrationTimeout
	if timeout <= 0 {
		timeout = defaultAssistRegistrationTimeout
	}
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	correlationID := uuid.NewString()
	send, waiter, err := runtime.assist.begin(correlationID)
	if err != nil {
		return err
	}
	if err := send(waitCtx, build(correlationID)); err != nil {
		runtime.assist.abandon(correlationID, waiter)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.Is(err, context.DeadlineExceeded):
			return ErrAssistRegistrationTimeout
		default:
			return fmt.Errorf("%w: %v", ErrAssistCloudUnavailable, err)
		}
	}
	select {
	case result := <-waiter:
		switch {
		case result.err != nil:
			return result.err
		case result.result == nil:
			return ErrAssistRegistrationDisconnected
		case !result.result.GetApplied():
			return &AssistRegistrationError{
				Code:    strings.TrimSpace(result.result.GetErrorCode()),
				Message: strings.TrimSpace(result.result.GetErrorMessage()),
			}
		default:
			return nil
		}
	case <-waitCtx.Done():
		runtime.assist.abandon(correlationID, waiter)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrAssistRegistrationTimeout
	}
}
