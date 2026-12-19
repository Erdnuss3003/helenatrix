//go:build !windows

package operations

import "golang.org/x/sys/unix"

func filesystemStatus(path string, warningPercent float64) Filesystem {
	result := Filesystem{Path: path}
	var stats unix.Statfs_t
	if err := unix.Statfs(path, &stats); err != nil {
		result.Error = err.Error()
		return result
	}
	result.TotalBytes = stats.Blocks * uint64(stats.Bsize)
	result.FreeBytes = stats.Bavail * uint64(stats.Bsize)
	if result.TotalBytes > 0 {
		result.FreePercent = float64(result.FreeBytes) / float64(result.TotalBytes) * 100
	}
	result.Healthy = result.FreePercent >= warningPercent
	return result
}
