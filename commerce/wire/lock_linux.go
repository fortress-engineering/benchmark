package wire

import (
	"os"
	"syscall"
)

// A separate lock inode remains stable across snapshot replacement.
// Closing the descriptor releases the lock even after process death.
func acquire(name string) *os.File {
	file, err := os.OpenFile(name, os.O_CREATE|os.O_RDWR, 0600)
	must(err)
	for {
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			break
		}
	}
	must(err)
	return file
}
func syncDirectory() {
	d, err := os.Open(".")
	must(err)
	defer d.Close()
	must(d.Sync())
}
