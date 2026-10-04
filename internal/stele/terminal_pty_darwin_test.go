package stele

import (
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
		grant  = 0x20007454 // TIOCPTYGRANT
		unlock = 0x20007452 // TIOCPTYUNLK
		name   = 0x40807453 // TIOCPTYGNAME
	)
	var path [128]byte
	for _, request := range []struct {
		code uintptr
		arg  uintptr
	}{{grant, 0}, {unlock, 0}, {name, uintptr(unsafe.Pointer(&path[0]))}} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), request.code, request.arg); errno != 0 {
			t.Skipf("pseudo-terminal ioctl %#x: %v", request.code, errno)
		}
	}
	length := 0
	for length < len(path) && path[length] != 0 {
		length++
	}
	slave, err := os.OpenFile(string(path[:length]), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("open the pseudo-terminal slave: %v", err)
	}
	t.Cleanup(func() { _ = slave.Close() })
	return slave
}
