package netpath

import "net"

// TuneUDPBuffers sets OS UDP socket receive and send buffers using a
// macOS-safe step-down ladder (4 MiB -> 2 MiB -> 1 MiB -> 512 KiB).
// macOS XNU rejects buffer requests >= 8 MiB because of kernel mbuf overhead,
// so stepping down picks the largest size accepted by the host kernel.
func TuneUDPBuffers(conn *net.UDPConn) {
	if conn == nil {
		return
	}
	sizes := []int{4 << 20, 2 << 20, 1 << 20, 512 << 10}
	for _, size := range sizes {
		if err := conn.SetReadBuffer(size); err == nil {
			break
		}
	}
	for _, size := range sizes {
		if err := conn.SetWriteBuffer(size); err == nil {
			break
		}
	}
}
