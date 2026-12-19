//go:build windows

package operations

import (
	"golang.org/x/sys/windows"
	"path/filepath"
)

func filesystemStatus(path string, warningPercent float64) Filesystem {
	result := Filesystem{Path: path}
	absolute, err := filepath.Abs(path)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	pointer, err := windows.UTF16PtrFromString(absolute)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	var available, total, free uint64
	if err = windows.GetDiskFreeSpaceEx(pointer, &available, &total, &free); err != nil {
		result.Error = err.Error()
		return result
	}
	result.TotalBytes, result.FreeBytes = total, available
	if total > 0 {
		result.FreePercent = float64(available) / float64(total) * 100
	}
	result.Healthy = result.FreePercent >= warningPercent
	return result
}
