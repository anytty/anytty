//go:build windows

package netpath

import (
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

const sioUDPConnReset = 0x9800000C // IOC_IN | IOC_VENDOR | 12

// DisableUDPConnReset disables Windows WSAECONNRESET errors on unconnected
// UDP sockets when an ICMP Port Unreachable arrives from an unreachable peer.
func DisableUDPConnReset(conn *net.UDPConn) {
	if conn == nil {
		return
	}
	raw, err := conn.SyscallConn()
	if err != nil {
		return
	}
	_ = raw.Control(func(fd uintptr) {
		var bytesReturned uint32
		var flag uint32
		_ = windows.WSAIoctl(
			windows.Handle(fd),
			sioUDPConnReset,
			(*byte)(unsafe.Pointer(&flag)),
			uint32(unsafe.Sizeof(flag)),
			nil,
			0,
			&bytesReturned,
			nil,
			0,
		)
	})
}
