package vault

import (
	"os"
	"syscall"
	"time"
)

// CreationTime returns the birth time of a file, or its modification time.
func CreationTime(path string) (time.Time, error) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, err
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Birthtimespec.Sec > 0 {
		return time.Unix(st.Birthtimespec.Unix()), nil
	}
	return info.ModTime(), nil
}
