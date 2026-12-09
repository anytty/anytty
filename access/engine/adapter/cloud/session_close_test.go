package cloud

import (
	"context"
	"errors"
	"testing"
	"time"

	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
)

func TestCloudSignalingTerminationClassifiesAdminAndTransientClose(t *testing.T) {
	admin := cloudSignalingTermination(&cloudclient.SignalSessionCloseError{
		Code:    cloudv1.SignalSessionCloseCode_SIGNAL_SESSION_CLOSE_CODE_ADMIN_DISCONNECT,
		Message: "maintenance window",
	})
	var runtimeErr *clientruntime.Error
	if !errors.As(admin, &runtimeErr) || runtimeErr.Retryable || runtimeErr.Code != clientruntime.ErrorConnectionStopped || runtimeErr.Message != "maintenance window" {
		t.Fatalf("admin termination = %#v", admin)
	}
	classified := cloudConnectionError(&cloudclient.SignalSessionCloseError{
		Code:    cloudv1.SignalSessionCloseCode_SIGNAL_SESSION_CLOSE_CODE_ADMIN_DISCONNECT,
		Message: "account policy changed",
	})
	if !errors.As(classified, &runtimeErr) || runtimeErr.Retryable || runtimeErr.Code != clientruntime.ErrorConnectionStopped || runtimeErr.Message != "account policy changed" {
		t.Fatalf("pre-ready admin classification = %#v", classified)
	}

	transient := cloudSignalingTermination(errors.New("edge unavailable"))
	if !errors.As(transient, &runtimeErr) || !runtimeErr.Retryable || runtimeErr.Code != clientruntime.ErrorUnavailable {
		t.Fatalf("transient termination = %#v", transient)
	}
}

func TestAdministrativeCloseCancelsSetupContextWithTypedCause(t *testing.T) {
	signaling := &testCloudSignalLifecycle{done: make(chan struct{})}
	ctx, stop := cloudPeerSetupContext(context.Background(), signaling)
	defer stop()
	signaling.err = &cloudclient.SignalSessionCloseError{
		Code:    cloudv1.SignalSessionCloseCode_SIGNAL_SESSION_CLOSE_CODE_ADMIN_DISCONNECT,
		Message: "device access revoked",
	}
	close(signaling.done)

	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("setup context ignored administrative close")
	}
	err, ended := cloudSignalTerminalError(signaling)
	if !ended || !cloudclient.IsAdminDisconnect(err) || err.Error() != "device access revoked" {
		t.Fatalf("terminal error = %v (ended=%v)", err, ended)
	}
}

type testCloudSignalLifecycle struct {
	done chan struct{}
	err  error
}

func (lifecycle *testCloudSignalLifecycle) Done() <-chan struct{} { return lifecycle.done }
func (lifecycle *testCloudSignalLifecycle) Err() error            { return lifecycle.err }
