package memory_test

import (
	"context"
	"testing"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/contracttest"
	"github.com/anytty/anytty/shared/transport/memory"
)

type memoryFactory struct{}

func (memoryFactory) NewPair(context.Context) (transport.Session, transport.Session, func(), error) {
	client, server, err := memory.NewSessionPair()
	if err != nil {
		return nil, nil, nil, err
	}
	return client, server, func() {
		_ = client.Close()
		_ = server.Close()
	}, nil
}

func TestSessionContract(t *testing.T) {
	contracttest.Run(t, memoryFactory{})
}
