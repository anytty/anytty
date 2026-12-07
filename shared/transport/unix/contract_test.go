package unix_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/contracttest"
	"github.com/anytty/anytty/shared/transport/streammux"
	unixtransport "github.com/anytty/anytty/shared/transport/unix"
)

type unixFactory struct{}

func (unixFactory) NewPair(ctx context.Context) (client, server transport.Session, cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "anytty-unix-contract-")
	if err != nil {
		return nil, nil, nil, err
	}
	path := filepath.Join(dir, "session.sock")
	listener, err := unixtransport.NewListener(path)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, nil, nil, err
	}
	cleanup = func() {
		_ = listener.Close()
		_ = os.RemoveAll(dir)
	}

	if ctx == nil {
		ctx = context.Background()
	}
	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	clientRaw, err := unixtransport.DialContext(dialCtx, path)
	if err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	serverRaw, err := listener.Accept(dialCtx)
	if err != nil {
		_ = clientRaw.Close()
		cleanup()
		return nil, nil, nil, err
	}
	clientSession, err := unixtransport.NewSession(clientRaw, path, streammux.IDSpaceLow)
	if err != nil {
		_ = serverRaw.Close()
		cleanup()
		return nil, nil, nil, err
	}
	serverSession, err := unixtransport.NewSession(serverRaw, path, streammux.IDSpaceHigh)
	if err != nil {
		_ = clientSession.Close()
		cleanup()
		return nil, nil, nil, err
	}

	cleanup = func() {
		_ = clientSession.Close()
		_ = serverSession.Close()
		_ = listener.Close()
		_ = os.RemoveAll(dir)
	}
	return clientSession, serverSession, cleanup, nil
}

func TestSessionContract(t *testing.T) {
	contracttest.Run(t, unixFactory{})
}
