package vault

import (
	"os"
	"syscall"
	"time"
)

// CreationTime returns the creation time of a file, or its modification time.
func CreationTime(path string) (time.Time, error) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, err
	}
	if d, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		if ns := d.CreationTime.Nanoseconds(); ns > 0 {
			return time.Unix(0, ns), nil
		}
	}
	return info.ModTime(), nil
}
