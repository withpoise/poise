package stele

import (
	"fmt"
	"os"
	"syscall"
	"testing"
	"unsafe"
)

// openPseudoTerminal opens a pseudo-terminal and returns its slave side, a
// real terminal for a test to give a command as standard input.
func openPseudoTerminal(t *testing.T) *os.File {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	t.Cleanup(func() { _ = master.Close() })
	const (
		unlockRequest = 0x40045431 // TIOCSPTLCK
		numberRequest = 0x80045430 // TIOCGPTN
	)
	var unlocked, number uint32
	for _, request := range []struct {
		code uintptr
		arg  *uint32
	}{{unlockRequest, &unlocked}, {numberRequest, &number}} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), request.code, uintptr(unsafe.Pointer(request.arg))); errno != 0 {
			t.Skipf("pseudo-terminal ioctl %#x: %v", request.code, errno)
		}
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("open the pseudo-terminal slave: %v", err)
	}
	t.Cleanup(func() { _ = slave.Close() })
	return slave
}
