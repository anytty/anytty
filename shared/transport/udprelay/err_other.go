//go:build !unix && !windows

package udprelay

func isTransientReadError(error) bool {
	return false
}
