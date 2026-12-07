// Package ssh exposes a first-class transport.Session over an already
// established SSH channel. It carries reliable, ordered MessageStreams only;
// SSH is a route, not a media transport.
package ssh

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/anytty/anytty/shared/transport"
	gossh "golang.org/x/crypto/ssh"
)

const hostKeyBindingDomain = "anytty/transport/ssh/host-key\x00"

// HostKeyBinding derives the neutral SSH host-key channel binding from a
// verified host public key. Both peers derive the same hash; the kind is
// converted to remoteauth's SSH host-key wire truth at the auth boundary.
func HostKeyBinding(key gossh.PublicKey) (transport.ChannelBinding, error) {
	if !validPublicKey(key) {
		return transport.ChannelBinding{}, errors.New("transport/ssh: nil or invalid host key")
	}
	marshaled := key.Marshal()
	if len(marshaled) == 0 {
		return transport.ChannelBinding{}, errors.New("transport/ssh: host key marshal is empty")
	}
	digest := sha256.Sum256(append([]byte(hostKeyBindingDomain), marshaled...))
	binding := transport.ChannelBinding{Kind: transport.ChannelBindingSSHHostKey, Hash: digest}
	if err := binding.Validate(); err != nil {
		return transport.ChannelBinding{}, err
	}
	return binding, nil
}

// VerifyHostKeyFingerprints verifies an already-negotiated host key against at
// least one pinned SHA256 fingerprint (the format ssh.FingerprintSHA256 emits).
// Empty pin sets fail closed.
func VerifyHostKeyFingerprints(key gossh.PublicKey, fingerprints []string) error {
	if !validPublicKey(key) {
		return errors.New("transport/ssh: nil or invalid host key")
	}
	pins := make(map[string]struct{}, len(fingerprints))
	for _, value := range fingerprints {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" || trimmed != value {
			return errors.New("transport/ssh: host key fingerprint must be non-empty and canonical")
		}
		pins[trimmed] = struct{}{}
	}
	if len(pins) == 0 {
		return errors.New("transport/ssh: at least one pinned host key fingerprint is required")
	}
	fingerprint := gossh.FingerprintSHA256(key)
	if _, ok := pins[fingerprint]; !ok {
		return fmt.Errorf("transport/ssh: host key fingerprint %q is not pinned", fingerprint)
	}
	return nil
}

func validPublicKey(key gossh.PublicKey) bool {
	if key == nil {
		return false
	}
	value := reflect.ValueOf(key)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return !value.IsNil()
	default:
		return true
	}
}
