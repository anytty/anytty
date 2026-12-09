package ssh

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/anytty/anytty/access/engine/adapter/direct"
	"github.com/anytty/anytty/access/engine/endpoint"
	"github.com/anytty/anytty/access/engine/port"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	"github.com/anytty/anytty/shared/remoteauth"
)

// PairingConnector 通过 SSH direct-tcpip 到达 pool 的 loopback TCP/TLS listener，并复用公共 PairingService。
// SSH 只负责可达性和 host key pin；DeviceIdentity、claim 与 grant 仍在端到端 TLS exporter 绑定的会话内校验和签发。
type PairingConnector struct {
	Credentials    port.SSHCredentialSource
	ConnectTimeout time.Duration
	NetworkDialer  direct.ContextDialer
	Now            func() time.Time
}

// Redeem 只处理 request 指定的 SSH Route，完成后无论成功失败都会关闭 SSH client。
func (connector *PairingConnector) Redeem(ctx context.Context, request clientruntime.AttemptRequest, pairing remoteauth.ClientPairingRequest) (result remoteauth.PairingExchangeResult, err error) {
	if connector == nil || connector.Credentials == nil {
		return result, fmt.Errorf("SSH pairing connector dependencies are incomplete")
	}
	if err := clientruntime.ValidatePairingAttempt(request, pairing); err != nil {
		return result, err
	}
	route := request.Route()
	if route.Kind != endpoint.RouteSSHWebRTCTCP || len(route.HostKeyFingerprints) == 0 {
		return result, fmt.Errorf("SSH pairing Route requires pinned host keys")
	}
	remoteLocators := sshRemoteLocators(route)
	if len(remoteLocators) == 0 {
		return result, fmt.Errorf("SSH pairing Route requires a remote pool address")
	}
	credential, err := connector.Credentials.ResolveSSHCredential(ctx, route.SSHCredentialRef, route.CredentialDescriptor)
	if err != nil {
		return result, fmt.Errorf("resolve SSH pairing credential: %w", err)
	}
	timeout := connector.ConnectTimeout
	if timeout <= 0 {
		timeout = defaultConnectTimeout
	}
	sshClient, dialErr := dialSSHClient(ctx, route, credential.AuthMethods, timeout, connector.NetworkDialer)
	releaseErr := credential.Release()
	if dialErr != nil || releaseErr != nil {
		if sshClient != nil {
			_ = sshClient.Close()
		}
		return result, errors.Join(dialErr, releaseErr)
	}
	defer func() {
		if closeErr := sshClient.Close(); closeErr != nil && !errors.Is(closeErr, net.ErrClosed) {
			err = errors.Join(err, closeErr)
		}
	}()
	return (&direct.PairingConnector{
		RouteKind:     endpoint.RouteSSHWebRTCTCP,
		Locators:      remoteLocators,
		NetworkDialer: sshClientDialer{client: sshClient},
		DisableQUIC:   true,
		Now:           connector.Now,
	}).Redeem(ctx, request, pairing)
}
