package cloud

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	cloudprotocol "github.com/anytty/anytty/access/transport/protocol"
	"github.com/anytty/anytty/access/transport/ticket"
	"github.com/anytty/anytty/access/transport/webrtc"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestAssistBridgeCorrelatesResponse(t *testing.T) {
	runtime, _ := daemonRuntimeFixture(t, webrtc.Answerer{})
	outbound := make(chan *cloudv1.AgentEvent, 4)
	runtime.installAssistTransport("fixture-connection", outbound)
	t.Cleanup(func() { runtime.clearAssistTransport("fixture-connection") })

	delivered := make(chan struct{})
	go func() {
		event := <-outbound
		register := event.GetAssistCodeRegister()
		if register == nil {
			close(delivered)
			return
		}
		runtime.deliverAssistResult(&cloudv1.EdgeAssistCodeResult{CorrelationId: register.GetCorrelationId(), Applied: true})
		close(delivered)
	}()

	expires := time.Now().Add(time.Minute).UTC().Truncate(time.Millisecond)
	if err := runtime.RegisterAssistCode(context.Background(), "842917304", expires); err != nil {
		t.Fatalf("register assist code: %v", err)
	}
	select {
	case <-delivered:
	case <-time.After(2 * time.Second):
		t.Fatal("assist register event was not delivered")
	}
}

func TestAssistBridgeUsesDistinctCorrelationIDs(t *testing.T) {
	runtime, _ := daemonRuntimeFixture(t, webrtc.Answerer{})
	outbound := make(chan *cloudv1.AgentEvent, 8)
	runtime.installAssistTransport("fixture-connection", outbound)
	t.Cleanup(func() { runtime.clearAssistTransport("fixture-connection") })

	const requests = 8
	seen := make(chan string, requests)
	go func() {
		for index := 0; index < requests; index++ {
			event := <-outbound
			register := event.GetAssistCodeRegister()
			if register == nil {
				seen <- ""
				continue
			}
			seen <- register.GetCorrelationId()
			runtime.deliverAssistResult(&cloudv1.EdgeAssistCodeResult{CorrelationId: register.GetCorrelationId(), Applied: true})
		}
	}()

	var wait sync.WaitGroup
	failures := make(chan error, requests)
	for index := 0; index < requests; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			failures <- runtime.RegisterAssistCode(context.Background(), "842917304", time.Now().Add(time.Minute))
		}()
	}
	wait.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatalf("concurrent registration: %v", err)
		}
	}
	close(seen)
	correlations := make(map[string]struct{}, requests)
	for correlationID := range seen {
		if correlationID == "" {
			t.Fatal("assist register event was not a registration")
		}
		if _, duplicate := correlations[correlationID]; duplicate {
			t.Fatalf("duplicate correlation ID %q", correlationID)
		}
		correlations[correlationID] = struct{}{}
	}
	if len(correlations) != requests {
		t.Fatalf("correlation IDs = %d, want %d", len(correlations), requests)
	}
}

func TestAssistBridgeTimeoutAndDisconnectFailWaiters(t *testing.T) {
	t.Run("timeout", func(t *testing.T) {
		runtime, _ := daemonRuntimeFixture(t, webrtc.Answerer{})
		runtime.config.AssistRegistrationTimeout = 30 * time.Millisecond
		outbound := make(chan *cloudv1.AgentEvent, 1)
		runtime.installAssistTransport("fixture-connection", outbound)
		t.Cleanup(func() { runtime.clearAssistTransport("fixture-connection") })

		err := runtime.RegisterAssistCode(context.Background(), "842917304", time.Now().Add(time.Minute))
		if !errors.Is(err, ErrAssistRegistrationTimeout) {
			t.Fatalf("timeout error = %v", err)
		}
		if pending := runtime.assist.pendingCount(); pending != 0 {
			t.Fatalf("timed-out request remained pending: %d", pending)
		}
	})

	t.Run("disconnect", func(t *testing.T) {
		runtime, _ := daemonRuntimeFixture(t, webrtc.Answerer{})
		outbound := make(chan *cloudv1.AgentEvent, 1)
		runtime.installAssistTransport("fixture-connection", outbound)
		t.Cleanup(func() { runtime.clearAssistTransport("fixture-connection") })

		failed := make(chan error, 1)
		go func() {
			failed <- runtime.RegisterAssistCode(context.Background(), "842917304", time.Now().Add(time.Minute))
		}()
		select {
		case <-outbound:
		case <-time.After(2 * time.Second):
			t.Fatal("assist register event was not sent")
		}
		runtime.clearAssistTransport("fixture-connection")
		select {
		case err := <-failed:
			if !errors.Is(err, ErrAssistRegistrationDisconnected) {
				t.Fatalf("disconnect error = %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("disconnect did not wake the assist waiter")
		}
	})
}

func TestAssistCodeRequiresActiveEdge(t *testing.T) {
	runtime, _ := daemonRuntimeFixture(t, webrtc.Answerer{})
	runtime.clearAgentReady("fixture-connection")
	if err := runtime.RegisterAssistCode(context.Background(), "842917304", time.Now().Add(time.Minute)); !errors.Is(err, ErrAssistCloudUnavailable) {
		t.Fatalf("inactive Edge registration error = %v", err)
	}
	if err := runtime.CancelAssistCode(context.Background(), "842917304"); !errors.Is(err, ErrAssistCloudUnavailable) {
		t.Fatalf("inactive Edge cancel error = %v", err)
	}
}

func TestAssistCodeRegistrationOverAgentGateway(t *testing.T) {
	runtime, _ := daemonRuntimeFixture(t, webrtc.Answerer{})
	runtime.clearAgentReady("fixture-connection")
	gateway := &daemonAssistAgentGateway{register: make(chan *cloudv1.AgentAssistCodeRegister, 1), cancel: make(chan *cloudv1.AgentAssistCodeCancel, 1)}
	locator := startDaemonTestAgentGateway(t, gateway)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runtime.connectEdge(ctx, runtime.currentRecord().DaemonID, &cloudv1.SignedEnvelope{KeyId: "test-binding"}, locator, 0)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("cloud connectEdge shutdown: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("cloud connectEdge did not stop")
		}
	})
	waitForCloudAssistActive(t, runtime)

	expires := time.Now().Add(time.Minute).UTC().Truncate(time.Millisecond)
	if err := runtime.RegisterAssistCode(ctx, "842917304", expires); err != nil {
		t.Fatalf("register assist code over AgentGateway: %v", err)
	}
	select {
	case register := <-gateway.register:
		if register.GetAssistCode() != "842917304" || !register.GetExpiresAt().AsTime().Equal(expires) {
			t.Fatalf("AgentGateway register = %+v", register)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("AgentGateway did not receive the assist registration")
	}
	if err := runtime.CancelAssistCode(ctx, "842917304"); err != nil {
		t.Fatalf("cancel assist code over AgentGateway: %v", err)
	}
	select {
	case cancelEvent := <-gateway.cancel:
		if cancelEvent.GetAssistCode() != "842917304" {
			t.Fatalf("AgentGateway cancel = %+v", cancelEvent)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("AgentGateway did not receive the assist cancellation")
	}
}

func TestAssistCodeEdgeRejectionKeepsAgentGatewayStream(t *testing.T) {
	runtime, _ := daemonRuntimeFixture(t, webrtc.Answerer{})
	runtime.clearAgentReady("fixture-connection")
	gateway := &daemonAssistAgentGateway{
		register:       make(chan *cloudv1.AgentAssistCodeRegister, 1),
		cancel:         make(chan *cloudv1.AgentAssistCodeCancel, 1),
		rejectRegister: true,
	}
	locator := startDaemonTestAgentGateway(t, gateway)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runtime.connectEdge(ctx, runtime.currentRecord().DaemonID, &cloudv1.SignedEnvelope{KeyId: "test-binding"}, locator, 0)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("cloud connectEdge shutdown: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("cloud connectEdge did not stop")
		}
	})
	waitForCloudAssistActive(t, runtime)

	err := runtime.RegisterAssistCode(ctx, "842917304", time.Now().Add(time.Minute))
	if !errors.Is(err, ErrAssistRegistrationRejected) {
		t.Fatalf("Edge rejection error = %v", err)
	}
	if err := runtime.CancelAssistCode(ctx, "842917304"); err != nil {
		t.Fatalf("AgentGateway stream did not survive rejection: %v", err)
	}
}

func waitForCloudAssistActive(t *testing.T, runtime *Runtime) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !runtime.cloudActive() {
		if time.Now().After(deadline) {
			t.Fatal("Cloud AgentGateway did not become active")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type daemonAssistAgentGateway struct {
	cloudv1.UnimplementedAgentGatewayServer
	register       chan *cloudv1.AgentAssistCodeRegister
	cancel         chan *cloudv1.AgentAssistCodeCancel
	rejectRegister bool
}

func (gateway *daemonAssistAgentGateway) Connect(stream cloudv1.AgentGateway_ConnectServer) error {
	now := time.Now().UTC().Add(-time.Second)
	challenge := &cloudv1.EdgeChallenge{
		Nonce: bytes.Repeat([]byte{0x61}, ticket.EdgeChallengeNonceSize), EdgeId: "edge-runtime-test", EdgeBootId: "edge-runtime-boot", StreamId: "edge-runtime-stream",
		IssuedAt: timestamppb.New(now), ExpiresAt: timestamppb.New(now.Add(ticket.EdgeChallengeLifetime)), Target: cloudv1.EdgeChallengeTarget_EDGE_CHALLENGE_TARGET_AGENT_GATEWAY,
	}
	if err := stream.Send(&cloudv1.EdgeCommand{
		ProtocolVersion: cloudprotocol.AgentGatewayVersion, MessageId: "challenge", SenderId: challenge.GetEdgeId(), BootId: challenge.GetEdgeBootId(), ConnectionId: challenge.GetStreamId(),
		StreamSeq: 1, SentAt: challenge.GetIssuedAt(), Payload: &cloudv1.EdgeCommand_Challenge{Challenge: challenge},
	}); err != nil {
		return err
	}
	hello, err := stream.Recv()
	if err != nil {
		return err
	}
	if err := stream.Send(&cloudv1.EdgeCommand{
		ProtocolVersion: cloudprotocol.AgentGatewayVersion, MessageId: "ready", SenderId: challenge.GetEdgeId(), BootId: challenge.GetEdgeBootId(), ConnectionId: hello.GetConnectionId(),
		StreamSeq: 2, SentAt: timestamppb.Now(), Payload: &cloudv1.EdgeCommand_Ready{Ready: &cloudv1.AgentReady{
			Generation: 1, Heartbeat: &cloudv1.HeartbeatPolicy{Interval: durationpb.New(time.Hour), Timeout: durationpb.New(2 * time.Hour)},
			DaemonState: &cloudv1.DaemonStateRecord{DaemonId: "daemon-runtime-test", State: cloudv1.DaemonState_DAEMON_STATE_ACTIVE, StateRevision: 1},
		}},
	}); err != nil {
		return err
	}
	for {
		event, err := stream.Recv()
		if err != nil {
			return err
		}
		switch {
		case event.GetLifecycleResult() != nil:
			continue
		case event.GetAssistCodeRegister() != nil:
			register := event.GetAssistCodeRegister()
			select {
			case gateway.register <- register:
			default:
			}
			result := &cloudv1.EdgeAssistCodeResult{CorrelationId: register.GetCorrelationId(), Applied: !gateway.rejectRegister}
			if gateway.rejectRegister {
				result.ErrorCode = "ASSIST_CODE_INVALID"
				result.ErrorMessage = "test Edge rejection"
			}
			if err := stream.Send(&cloudv1.EdgeCommand{Payload: &cloudv1.EdgeCommand_AssistCodeResult{AssistCodeResult: result}}); err != nil {
				return err
			}
		case event.GetAssistCodeCancel() != nil:
			cancelEvent := event.GetAssistCodeCancel()
			select {
			case gateway.cancel <- cancelEvent:
			default:
			}
			if err := stream.Send(&cloudv1.EdgeCommand{Payload: &cloudv1.EdgeCommand_AssistCodeResult{AssistCodeResult: &cloudv1.EdgeAssistCodeResult{
				CorrelationId: cancelEvent.GetCorrelationId(), Applied: true,
			}}}); err != nil {
				return err
			}
		}
	}
}
