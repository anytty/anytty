package datachannel

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/contracttest"
	"github.com/anytty/anytty/shared/transport/streammux"
)

// orderedCloseChannel models a reliable ordered channel's close notification:
// frames already handed to the peer transport are consumed before the close
// handler fires. The raw datachannel.Transport intentionally drops unread
// frames once its close handler runs (legacy behavior); a real ordered
// DataChannel delivers write-before-close messages first. The wrapper keeps the
// contract test focused on Session semantics without changing the raw API.
type orderedCloseChannel struct {
	*fakeChannel
	peerTransport *Transport
}

func (channel *orderedCloseChannel) Close() error {
	waitPeerReceiveDrained(channel.peerTransport)
	return channel.fakeChannel.Close()
}

func waitPeerReceiveDrained(peer *Transport) {
	if peer == nil {
		return
	}
	deadline := time.Now().Add(time.Second)
	for {
		peer.recvMu.Lock()
		drained := len(peer.recvQueue) == 0
		peer.recvMu.Unlock()
		if drained {
			return
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// datachannelContractFactory builds a pair of datachannel Sessions over the
// existing fake Channel endpoints. The media channels are a second fake pair so
// the complete-frame/keyframe/stats cases run (UnreliableMedia=true).
type datachannelContractFactory struct{}

var (
	contractClientBinding = transport.ChannelBinding{
		Kind: transport.ChannelBindingDTLSCertSHA256,
		Hash: sha256.Sum256([]byte("anytty/transport/datachannel/contract/client")),
	}
	contractServerBinding = transport.ChannelBinding{
		Kind: transport.ChannelBindingDTLSCertSHA256,
		Hash: sha256.Sum256([]byte("anytty/transport/datachannel/contract/server")),
	}
)

func (datachannelContractFactory) NewPair(context.Context) (transport.Session, transport.Session, func(), error) {
	clientChannel, serverChannel := newFakeChannelPair()
	clientMediaChannel, serverMediaChannel := newFakeChannelPair()

	clientWrapped := &orderedCloseChannel{fakeChannel: clientChannel}
	serverWrapped := &orderedCloseChannel{fakeChannel: serverChannel}
	clientRaw := New(clientWrapped)
	serverRaw := New(serverWrapped)
	clientWrapped.peerTransport = serverRaw
	serverWrapped.peerTransport = clientRaw

	client, err := NewSession(clientRaw, clientMediaChannel, contractClientBinding, streammux.IDSpaceLow)
	if err != nil {
		_ = serverRaw.Close()
		return nil, nil, nil, err
	}
	server, err := NewSession(serverRaw, serverMediaChannel, contractServerBinding, streammux.IDSpaceHigh)
	if err != nil {
		_ = client.Close()
		return nil, nil, nil, err
	}
	cleanup := func() {
		_ = client.Close()
		_ = server.Close()
	}
	return client, server, cleanup, nil
}

func TestSessionContract(t *testing.T) {
	contracttest.Run(t, datachannelContractFactory{})
}

// The concrete media implementation powers the optional MediaFeedbackProbe
// contract case. Keeping the assertion in the test prevents the production
// package from depending on contracttest.
var _ contracttest.MediaFeedbackProbe = (*MediaSession)(nil)
