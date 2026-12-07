package contracttest

import (
	"context"
	"testing"

	"github.com/anytty/anytty/shared/transport"
)

type referenceFactory struct{}

func (referenceFactory) NewPair(context.Context) (transport.Session, transport.Session, func(), error) {
	client, server := newReferencePair()
	return client, server, func() {
		_ = client.Close()
		_ = server.Close()
	}, nil
}

func TestReferenceContract(t *testing.T) {
	Run(t, referenceFactory{})
}
