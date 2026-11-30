//go:build !darwin || !cgo

package main

// screenDisplaySize is unavailable on unsupported hosts.
func screenDisplaySize() (int, int) { return 0, 0 }

// ensureInputAccess is a no-op on unsupported hosts.
func ensureInputAccess() bool { return false }

// applyInput is a no-op on unsupported hosts; the dev video host still logs
// input events.
func applyInput([]byte) error { return nil }

// releaseHeldInput is a no-op on unsupported hosts.
func releaseHeldInput() {}
