//go:build js || wasm

package direct

import (
	"context"
	"errors"
	"syscall"
	"time"

	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	"github.com/anytty/anytty/shared/transport"
)

const defaultDirectQUICDialTimeout = 750 * time.Millisecond

func supportsDirectQUIC() bool { return false }

func dialFirstDirectQUIC(_ context.Context, _ []string, _ func(string, string, syscall.RawConn) error) (transport.Session, string, error) {
	return nil, "", errors.New("direct QUIC is unavailable on wasm")
}

func fillQUICConnectionSnapshot(_ *clientruntime.ConnectionSnapshot, _ transport.Session) bool {
	return false
}
