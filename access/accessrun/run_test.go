package accessrun

import (
	"bytes"
	"context"
	"testing"

	"github.com/anytty/anytty/access/assist"
	accessruntime "github.com/anytty/anytty/access/runtime"
	"github.com/anytty/anytty/access/sessions"
	"github.com/anytty/anytty/shared/remoteauth"
)

type runTestSessionControl struct {
	info   sessions.RemoteSessionInfo
	closed sessions.CloseReason
}

func (control *runTestSessionControl) Info() sessions.RemoteSessionInfo { return control.info }

func (control *runTestSessionControl) EffectiveLevel() remoteauth.AccessLevel {
	return control.info.Level
}

func (control *runTestSessionControl) SetViewOnly(bool) error { return nil }

func (control *runTestSessionControl) CloseWithReason(reason sessions.CloseReason) error {
	control.closed = reason
	return nil
}

func TestAssistBrokerOptionsWireCloudRegistrar(t *testing.T) {
	options := assistBrokerOptions(&accessruntime.CloudControl{})
	if options.Cloud == nil {
		t.Fatal("production assist broker has no Cloud registrar")
	}
	options.Random = bytes.NewReader(bytes.Repeat([]byte{0x63}, 4096))
	broker := assist.NewBroker(options)
	code, err := broker.CreateCode(context.Background(), assist.CreateCodeOptions{})
	if err != nil {
		t.Fatalf("local code issuance without Cloud: %v", err)
	}
	if code.CloudRegistered {
		t.Fatal("unavailable Cloud registrar reported success")
	}
}

func TestSessionGrantRevokerClosesOnlyReturnedGrants(t *testing.T) {
	registry := sessions.NewRegistry()
	account := &runTestSessionControl{info: sessions.RemoteSessionInfo{
		SessionID: "account-session", GrantID: "account-grant",
		Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModePersistent, Origin: remoteauth.GrantOriginAccountAttested,
	}}
	qr := &runTestSessionControl{info: sessions.RemoteSessionInfo{
		SessionID: "qr-session", GrantID: "qr-grant",
		Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModePersistent, Origin: remoteauth.GrantOriginQRClaim,
	}}
	registry.Track(account, nil)
	registry.Track(qr, nil)

	sessionGrantRevoker(registry)([]string{"account-grant"})
	if account.closed != sessions.CloseReasonAuthRevoked {
		t.Fatalf("account close reason = %v", account.closed)
	}
	if qr.closed != 0 {
		t.Fatalf("QR grant was closed with %v", qr.closed)
	}
	active := registry.ListActive()
	if len(active) != 1 || active[0].GrantID != "qr-grant" {
		t.Fatalf("active sessions = %+v", active)
	}
	sessionGrantRevoker(nil)([]string{"account-grant"})
}
