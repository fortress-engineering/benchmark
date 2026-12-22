package wire

import (
	"os"
	"syscall"
	"time"
)

// No sharing. Wait only on ERROR_SHARING_VIOLATION. The OS releases
// handles on process death, so no stale file removal protocol is needed.
func acquire(name string) *os.File {
	p, e := syscall.UTF16PtrFromString(name)
	must(e)
	limit := time.Now().Add(45 * time.Second)
	for {
		h, e := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		if e == nil {
			return os.NewFile(uintptr(h), name)
		}
		if e != syscall.Errno(32) || time.Now().After(limit) {
			panic(e)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// The local Windows contract covers process death, not power failure.
func syncDirectory() {}
