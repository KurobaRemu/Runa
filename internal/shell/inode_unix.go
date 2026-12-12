//go:build unix

package shell

import (
	"fmt"
	"os"
	"syscall"
)

// fileIdentity returns a stable dev:ino alias for an existing file. It lets
// two hard links, or a path and its symlink target, share one Document.
func fileIdentity(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("inode:%d:%d", uint64(stat.Dev), uint64(stat.Ino)), true
}
