//go:build darwin || linux

package stele

import (
	"os"
	"syscall"
	"unsafe"
)

// fileIsTerminal reports whether file is a terminal: the kernel answers the
// terminal attributes request only for a terminal. /dev/null, a pipe, a
// regular file, and every other character device answer "not a terminal".
func fileIsTerminal(file *os.File) bool {
	var attributes syscall.Termios
	arguments := uintptr(unsafe.Pointer(&attributes))
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), terminalAttributesRequest, arguments)
	return errno == 0
}
