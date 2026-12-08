//go:build unix

package natprofile

import (
	"errors"
	"syscall"
)

func isTransientReadError(err error) bool {
	return errors.Is(err, syscall.EMSGSIZE) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.ENOBUFS) ||
		errors.Is(err, syscall.EINTR)
}
