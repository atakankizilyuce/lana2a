//go:build unix

package managed

import (
	"os"
	"syscall"
)

func safePermissions(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Getuid() && info.Mode().Perm()&0022 == 0
}
