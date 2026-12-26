package kado

import "syscall"

// MoveFile publishes without replacing an existing ID. Unlike a hard link,
// it also works on Windows filesystems that disallow creating links.
func publishID(from, to string) error {
	src, err := syscall.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dst, err := syscall.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return syscall.MoveFile(src, dst)
}
