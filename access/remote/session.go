// Package remote owns the authorized remote Session-to-core-v2 boundary.
package remote

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/anytty/anytty/access/sessions"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
)

// SessionCore 是完成 remoteauth 后的唯一 core 边界。ServeSession 由
// local/unix 等自认证入口使用；ServeSessionWithControl 由 remote 入口使用，
// 复用已经在 control MessageStream 上完成的授权，不能再 AcceptStream。
type SessionCore interface {
	ServeSession(context.Context, transport.Session) error
	ServeSessionWithControl(context.Context, transport.Session, transport.MessageStream) error
}

// SessionServer 是 SessionCore 的别名，保留计划中的双命名。
type SessionServer = SessionCore

type outboundDrainer interface {
	Drain(context.Context) error
}

// drainSessionResponse flushes the final pairing/account frame before the
// Session is closed. The Session owns no raw Transport; adapters that can flush
// implement Drain (the WebRTC Session delegates to its reliable DataChannel).
func drainSessionResponse(ctx context.Context, session transport.Session) error {
	drainer, ok := session.(outboundDrainer)
	if !ok {
		return nil
	}
	drainCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return drainer.Drain(drainCtx)
}

// SessionAcceptor 是远程 Session 进入 core-v2 的唯一授权入口。
// Identity、grant expiry/revoke 和 scope mapping 都属于 pool；信令结果不能预授权 session。
type SessionAcceptor struct {
	// SessionCore is the only post-authorization core boundary.
	SessionCore SessionCore
	Identity    remoteauth.Identity
	AccessStore *remoteauth.AccessStore
	Assist      remoteauth.AssistAuthorizer
	Account     remoteauth.AccountAttestationVerifier
	Random      io.Reader
	Now         func() time.Time
	// RequireMedia makes the WebRTC Answerer wait for the unordered media
	// DataChannel before constructing the Session. It is set by WebRTC
	// ingress that can serve desktop; non-WebRTC ingress ignores it.
	RequireMedia bool
}

// SessionRequiresMedia implements webrtc.MediaRequiredHandler without
// coupling access/remote to the WebRTC adapter. The Answerer only waits when
// this ingress can actually carry a desktop MediaSession.
func (acceptor SessionAcceptor) SessionRequiresMedia() bool {
	return acceptor.RequireMedia
}

// ServeSession 在一条 transport.Session 上完成 remoteauth，并把同一个 Session
// 与已经承载授权的 control MessageStream 交给 core。
//
// 流程固定为：读取 Session.PeerBinding -> 接受一次 control stream -> 在该
// stream 上运行现有 DeviceHello/CapabilityOpen 状态机 -> 用
// ServeSessionWithControl 交给 core。授权后不会再次 AcceptStream，也不会启动
// 第二条 reader。Pairing 模式在返回 grant 后关闭整条 Session，永不进入 core。
func (acceptor SessionAcceptor) ServeSession(ctx context.Context, session transport.Session) error {
	if acceptor.SessionCore == nil {
		if session != nil {
			_ = session.Close()
		}
		return fmt.Errorf("remote pool session core is not configured")
	}
	if session == nil {
		return fmt.Errorf("remote pool session is not configured")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	peerBinding, err := session.PeerBinding()
	if err != nil {
		_ = session.Close()
		return fmt.Errorf("bind remote session channel: %w", err)
	}
	binding, err := remoteauth.ChannelBindingFromTransport(peerBinding)
	if err != nil {
		_ = session.Close()
		return fmt.Errorf("bind remote session channel: %w", err)
	}
	if acceptor.AccessStore == nil || !acceptor.AccessStore.Available() {
		_ = session.Close()
		return fmt.Errorf("remote pool client access store is not configured")
	}
	if binding.Kind == remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_LOCAL_UNIX {
		_ = session.Close()
		return fmt.Errorf("remote pool session ingress rejects local Unix binding")
	}

	handedToCore := false
	defer func() {
		if !handedToCore {
			// Rejection and pairing both own the whole Session. The control
			// stream is closed with it; other sessions/listeners are untouched.
			_ = session.Close()
		}
	}()

	control, err := session.AcceptStream(ctx)
	if err != nil {
		return fmt.Errorf("accept remote session control stream: %w", err)
	}
	if control == nil {
		return fmt.Errorf("accept remote session control stream: empty stream")
	}
	carrier, err := remoteauth.NewMessageStreamTransport(control, session.Done())
	if err != nil {
		return err
	}
	result, err := (remoteauth.ServerHandshake{
		Identity: acceptor.Identity, AccessStore: acceptor.AccessStore, Assist: acceptor.Assist, Account: acceptor.Account,
		Random: acceptor.Random, Now: acceptor.Now,
	}).Accept(ctx, carrier, binding)
	if err != nil {
		_ = carrier.Close()
		return fmt.Errorf("authorize remote session: %w", err)
	}
	switch result.Mode {
	case remoteauth.ServerHandshakeModePairing:
		// PairingAccepted is the final frame on this Session; it must never be
		// reused as a business session. Flush the reliable DataChannel before
		// the deferred close terminates the control stream and the Session.
		if err := drainSessionResponse(ctx, session); err != nil {
			return fmt.Errorf("drain PairingExchange response: %w", err)
		}
		return nil
	case remoteauth.ServerHandshakeModeCapability:
	default:
		return fmt.Errorf("authorize remote session: unsupported handshake mode %d", result.Mode)
	}
	claims := result.Claims
	handedToCore = true
	ctx = sessions.WithRemoteSessionInfo(ctx, sessions.RemoteSessionInfo{
		GrantID: claims.GrantID, PrincipalID: claims.SubjectKeyFingerprint, ExpiresAt: claims.ExpiresAt,
		Level: claims.Policy.Level, Mode: claims.Policy.Mode, Origin: claims.Policy.Origin, Manage: claims.Policy.ManageAccess,
	})
	return acceptor.SessionCore.ServeSessionWithControl(ctx, session, control)
}

// GrantActive 让 Direct signaling 在分配 PeerConnection 前复用 pool-local 持久 grant 真值。
// DataChannel 仍必须完成完整 capability proof，preauth 结果不能进入 core。
func (acceptor SessionAcceptor) GrantActive(grantID string, expiresAt time.Time) bool {
	now := time.Now().UTC()
	if acceptor.Now != nil {
		now = acceptor.Now().UTC()
	}
	return acceptor.AccessStore != nil && acceptor.AccessStore.GrantActive(grantID, expiresAt, now)
}

func (acceptor SessionAcceptor) PairingClaimActive(digest, clientPublicKey []byte, expiresAt time.Time) bool {
	now := time.Now().UTC()
	if acceptor.Now != nil {
		now = acceptor.Now().UTC()
	}
	return acceptor.AccessStore != nil && acceptor.AccessStore.PairingClaimActive(digest, clientPublicKey, expiresAt, now)
}

// PairingAcceptor 是 owner-only local Unix pairing socket 的受限 pool 入口。
// 它复用同一 DeviceIdentity/AccessStore 与 channel-bound PairingExchange，但永远不持有 core server，因此 capability open 不能借此进入 terminal protocol。
type PairingAcceptor struct {
	Identity    remoteauth.Identity
	AccessStore *remoteauth.AccessStore
	Random      io.Reader
	Now         func() time.Time
}

// ServeSession 是 PairingAcceptor 的唯一入口。它接受一次 control
// stream，在同一 MessageStream 上完成 PairingOnly 状态机，然后关闭整条
// Session；它不持有 core，因此即使收到 CapabilityOpen 也不可能进入 terminal
// protocol。
func (acceptor PairingAcceptor) ServeSession(ctx context.Context, session transport.Session) error {
	if session == nil {
		return fmt.Errorf("remote pool pairing session is not configured")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if acceptor.AccessStore == nil || !acceptor.AccessStore.Available() {
		_ = session.Close()
		return fmt.Errorf("remote pool pairing store is not configured")
	}
	peerBinding, err := session.PeerBinding()
	if err != nil {
		_ = session.Close()
		return fmt.Errorf("bind pairing session channel: %w", err)
	}
	binding, err := remoteauth.ChannelBindingFromTransport(peerBinding)
	if err != nil {
		_ = session.Close()
		return fmt.Errorf("bind pairing session channel: %w", err)
	}
	if binding.Kind != remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_LOCAL_UNIX {
		_ = session.Close()
		return fmt.Errorf("owner-only pairing acceptor requires local Unix binding")
	}
	defer session.Close()
	control, err := session.AcceptStream(ctx)
	if err != nil {
		return fmt.Errorf("accept pairing control stream: %w", err)
	}
	if control == nil {
		return fmt.Errorf("accept pairing control stream: empty stream")
	}
	carrier, err := remoteauth.NewMessageStreamTransport(control, session.Done())
	if err != nil {
		return err
	}
	defer carrier.Close()
	result, err := (remoteauth.ServerHandshake{
		Identity: acceptor.Identity, AccessStore: acceptor.AccessStore, PairingOnly: true,
		Random: acceptor.Random, Now: acceptor.Now,
	}).Accept(ctx, carrier, binding)
	if err != nil {
		return fmt.Errorf("serve PairingExchange: %w", err)
	}
	if result.Mode != remoteauth.ServerHandshakeModePairing {
		return fmt.Errorf("pairing transport rejected non-pairing auth mode %d", result.Mode)
	}
	if err := drainSessionResponse(ctx, session); err != nil {
		return fmt.Errorf("drain PairingAccepted response: %w", err)
	}
	return nil
}
