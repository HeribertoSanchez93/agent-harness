//go:build !windows

package apply

import (
	"os"
	"syscall"
)

// hardLinks counts the names a file has.
func hardLinks(_ string, info os.FileInfo) uint64 {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(stat.Nlink)
	}
	return 1
}
