//go:build !darwin && !linux && !windows

package vault

import (
	"os"
	"time"
)

// CreationTime returns the modification time where no birth time is available.
func CreationTime(path string) (time.Time, error) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}
