package apply

import (
	"os"
	"syscall"
)

// hardLinks counts the names a file has. A file that cannot be asked counts
// as having one.
func hardLinks(file string, _ os.FileInfo) uint64 {
	open, err := os.Open(file)
	if err != nil {
		return 1
	}
	defer open.Close()
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(open.Fd()), &info); err != nil {
		return 1
	}
	return uint64(info.NumberOfLinks)
}
