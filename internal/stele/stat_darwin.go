package stele

import (
	"io/fs"
	"syscall"
)

// statTimes returns the change time in nanoseconds, the inode, and the
// device of a file, which a tool that restores modification times cannot
// set back.
func statTimes(info fs.FileInfo) (change int64, inode, device uint64) {
	raw, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, 0
	}
	return raw.Ctimespec.Nano(), raw.Ino, uint64(raw.Dev)
}
