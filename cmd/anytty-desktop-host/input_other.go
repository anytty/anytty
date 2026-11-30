//go:build !darwin || !cgo

package main

// ensureInputAccess is a no-op on unsupported hosts.
func ensureInputAccess() bool { return false }

// applyInput is a no-op on unsupported hosts; the dev video host still logs
// input events.
func applyInput([]byte) error { return nil }
