//go:build !windows && (!darwin || !cgo)

package endpointhost

// ScreenDisplaySize is unavailable on unsupported hosts.
func ScreenDisplaySize() (int, int) { return 0, 0 }

// MainDisplayBounds is unavailable on unsupported hosts.
func MainDisplayBounds() DisplayBounds { return DisplayBounds{} }

// LookupDisplayBounds is unavailable on unsupported hosts.
func LookupDisplayBounds(uint32) (DisplayBounds, bool) { return DisplayBounds{}, false }

// EnsureInputAccess is a no-op on unsupported hosts.
func EnsureInputAccess() bool { return false }

// ReleaseHeldInput is a no-op on unsupported hosts.
func ReleaseHeldInput() { releaseHeldInput() }

func releaseHeldInput() {}

// ApplyInput is a no-op on unsupported hosts. The endpoint host forces Linux
// sessions view-only rather than accepting input that cannot be injected.
func ApplyInput([]byte) error { return nil }

// ApplyInputAt is a no-op on unsupported hosts.
func ApplyInputAt([]byte, DisplayBounds) error { return nil }
