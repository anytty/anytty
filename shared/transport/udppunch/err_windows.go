//go:build windows

package udppunch

import (
	"errors"

	"golang.org/x/sys/windows"
)

func isTransientReadError(err error) bool {
	return errors.Is(err, windows.WSAEMSGSIZE) ||
		errors.Is(err, windows.WSAECONNRESET) ||
		errors.Is(err, windows.WSAENOBUFS)
}
