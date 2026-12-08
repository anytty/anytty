//go:build windows

package natprofile

import (
	"errors"

	"golang.org/x/sys/windows"
)

func isTransientReadError(err error) bool {
	return errors.Is(err, windows.WSAEMSGSIZE) ||
		errors.Is(err, windows.WSAECONNRESET) ||
		errors.Is(err, windows.WSAENOBUFS)
}
