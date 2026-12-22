package main

import (
	"os"
	"syscall"
	"time"
)

// MoveFile refuses to replace an existing file.
func publish(stage, name string) error {
	a, err := syscall.UTF16PtrFromString(stage)
	if err != nil {
		return err
	}
	b, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	return syscall.MoveFile(a, b)
}

func admit(path string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		h, e := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		if e == nil {
			return os.NewFile(uintptr(h), path), nil
		}
		if e != syscall.Errno(32) || time.Now().After(deadline) {
			return nil, e
		}
		time.Sleep(time.Millisecond * 2)
	}
}
