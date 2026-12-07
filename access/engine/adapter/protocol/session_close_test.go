package protocol

import (
	"testing"

	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
)

func TestClassifySessionClosedReasonIsTerminal(t *testing.T) {
	for reason, want := range map[remoteauthpb.SessionCloseReason]clientruntime.ErrorCode{
		remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_AUTH_REVOKED:    clientruntime.ErrorAuthRevoked,
		remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_AUTH_EXPIRED:    clientruntime.ErrorAuthExpired,
		remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_EPHEMERAL_ENDED: clientruntime.ErrorEphemeralEnded,
		remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_HOST_DENIED:     clientruntime.ErrorHostDenied,
	} {
		err := classifyTransportTerminalError(&internalprotocol.SessionClosedError{Reason: reason})
		if got := clientruntime.CodeOf(err); got != want {
			t.Fatalf("reason %s code = %s, want %s", reason, got, want)
		}
	}
}
