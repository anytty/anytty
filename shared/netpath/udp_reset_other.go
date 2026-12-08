//go:build !windows

package netpath

import "net"

// DisableUDPConnReset is a no-op on non-Windows platforms.
func DisableUDPConnReset(*net.UDPConn) {}
