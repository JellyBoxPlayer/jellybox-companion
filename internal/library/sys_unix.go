//go:build unix

package library

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func ownerOf(path string) owner {
	fi, err := os.Stat(path)
	if err != nil {
		return owner{}
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return owner{}
	}
	return owner{known: true, uid: int(st.Uid), gid: int(st.Gid), self: ids{os.Getuid(), os.Getgid()}}
}

func freeSpace(path string) (uint64, bool) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, false
	}
	return uint64(st.Bavail) * uint64(st.Bsize), true
}
