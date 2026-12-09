package ssh

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"testing"

	"github.com/anytty/anytty/access/engine/endpoint"
	golangssh "golang.org/x/crypto/ssh"
)

func TestSSHRouteProjectionKeepsUserHostExplicit(t *testing.T) {
	route := endpoint.AccessRoute{Host: "build@studio.example", Port: 2222}
	user, host := sshUserAndHost(route)
	if user != "build" || host != "studio.example" {
		t.Fatalf("SSH target = %q@%q", user, host)
	}
}

func TestPinnedHostKeyCallbackRejectsUnpinnedKey(t *testing.T) {
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := golangssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := golangssh.FingerprintSHA256(signer.PublicKey())
	if err := pinnedHostKeyCallback([]string{fingerprint})("host", &net.TCPAddr{}, signer.PublicKey()); err != nil {
		t.Fatal(err)
	}
	if err := pinnedHostKeyCallback([]string{"SHA256:not-the-key"})("host", &net.TCPAddr{}, signer.PublicKey()); err == nil {
		t.Fatal("unpinned host key unexpectedly accepted")
	}
}
