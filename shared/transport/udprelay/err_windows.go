//go:build windows

package udprelay

import (
	"errors"

	"golang.org/x/sys/windows"
)

func isTransientReadError(err error) bool {
	return errors.Is(err, windows.WSAECONNRESET) ||
		errors.Is(err, windows.WSAEHOSTUNREACH) ||
		errors.Is(err, windows.WSAENETUNREACH) ||
		errors.Is(err, windows.WSAEMSGSIZE) ||
		errors.Is(err, windows.WSAENOBUFS)
}
