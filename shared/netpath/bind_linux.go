package netpath

import (
	"errors"
	"net"

	"golang.org/x/sys/unix"
)

func interfaceBinder(iface net.Interface) func(uintptr, string) error {
	return func(fd uintptr, _ string) error {
		if err := unix.BindToDevice(int(fd), iface.Name); err != nil && !errors.Is(err, unix.EPERM) {
			return err
		}
		return nil
	}
}
