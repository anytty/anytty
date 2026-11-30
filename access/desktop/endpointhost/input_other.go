//go:build !darwin || !cgo

package endpointhost

// ScreenDisplaySize is unavailable on unsupported hosts.
func ScreenDisplaySize() (int, int) { return 0, 0 }

// EnsureInputAccess is a no-op on unsupported hosts.
func EnsureInputAccess() bool { return false }

// ApplyInput is a no-op on unsupported hosts; desktop video can still be
// streamed and input is logged/dropped by the endpoint host.
func ApplyInput([]byte) error { return nil }
