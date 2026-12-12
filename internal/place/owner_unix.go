//go:build unix

package place

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

func matchOwner(library, path string, recursive bool) {
	if os.Geteuid() != 0 {
		return
	}
	fi, err := os.Stat(library)
	if err != nil {
		return
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st.Uid == 0 {
		return
	}
	uid, gid := int(st.Uid), int(st.Gid)
	if !recursive {
		os.Lchown(path, uid, gid)
		return
	}
	filepath.WalkDir(path, func(q string, _ fs.DirEntry, err error) error {
		if err == nil {
			os.Lchown(q, uid, gid)
		}
		return nil
	})
}
