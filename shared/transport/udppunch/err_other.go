//go:build !unix && !windows

package udppunch

func isTransientReadError(error) bool {
	return false
}
