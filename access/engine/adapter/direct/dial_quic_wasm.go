//go:build js || wasm

package direct

import (
	"context"

	peeradapter "github.com/anytty/anytty/access/engine/adapter/peer"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	"github.com/anytty/anytty/shared/transport"
)

func (dialer *Dialer) tryConnectDirectQUIC(
	_ context.Context,
	_ clientruntime.AttemptRequest,
	_ peeradapter.PreparedAuthorization,
	_ func(string),
) (clientruntime.ReadyPeerSession, error, bool) {
	return nil, nil, false
}

func fillQUICConnectionSnapshot(_ *clientruntime.ConnectionSnapshot, _ transport.Session) {}
