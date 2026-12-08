//go:build !darwin && !freebsd && !openbsd && !netbsd && !dragonfly && !linux && !android

package quic

import "syscall"

func reusePortControl(_ string, _ string, _ syscall.RawConn) error {
	return nil
}
