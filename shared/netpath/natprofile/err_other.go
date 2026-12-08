//go:build !unix && !windows

package natprofile

func isTransientReadError(error) bool {
	return false
}
