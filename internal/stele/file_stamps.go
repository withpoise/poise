package stele

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"
)

// racyWindow is how close to the time of a stamp a modification or change
// time may lie before the stamp cannot prove a file unchanged: a file system
// with coarse timestamps can record a later edit under the same time. Git
// treats its index the same way.
const racyWindow = 2 * time.Second

// statRecord is what one stat call says about a path.
type statRecord struct {
	mode          fs.FileMode
	size          int64
	modified      int64
	changed       int64
	inode, device uint64
	present       bool
}

// sameSizeAndTime reports whether two stats of a file agree on its size and
// modification time, which is how the language server compares its snapshot
// with the disk. A host that must not serve an old answer compares the whole
// stamp.
func (record statRecord) sameSizeAndTime(other statRecord) bool {
	return record.size == other.size && record.modified == other.modified
}

// recordOf describes a file as stat reports it. The change time and the
// inode are what a tool that restores modification times cannot restore.
func recordOf(info fs.FileInfo) statRecord {
	changed, inode, device := statTimes(info)
	return statRecord{
		mode: info.Mode(), size: info.Size(), modified: info.ModTime().UnixNano(), changed: changed,
		inode: inode, device: device, present: true,
	}
}

// pathStamp is what stat, following links, and lstat, not following them,
// say about a path. A path that is missing has the zero stamp, so creating
// it changes the stamp.
type pathStamp struct {
	target statRecord
	link   statRecord
}

// stampOf stamps a path.
func stampOf(path string) pathStamp {
	var stamp pathStamp
	if info, err := os.Lstat(path); err == nil {
		stamp.link = recordOf(info)
	}
	if info, err := os.Stat(path); err == nil {
		stamp.target = recordOf(info)
	}
	return stamp
}

// racy reports whether the stamp lies too close to the time it was taken to
// prove the path unchanged, so that its content must be compared.
func (stamp pathStamp) racy(taken time.Time) bool {
	for _, record := range []statRecord{stamp.target, stamp.link} {
		for _, nanos := range []int64{record.modified, record.changed} {
			if record.present && taken.Sub(time.Unix(0, nanos)) < racyWindow {
				return true
			}
		}
	}
	return false
}

// namesDigest fingerprints the names of a directory, for a directory stamp
// that is too recent to be trusted.
func namesDigest(path string) string {
	entries, err := os.ReadDir(path)
	if err != nil {
		return "unreadable"
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name()+choose(entry.IsDir(), "/", ""))
	}
	slices.Sort(names)
	return sha256Hex([]byte(strings.Join(names, "\x00")))
}
