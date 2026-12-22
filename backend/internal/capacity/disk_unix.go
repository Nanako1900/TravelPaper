//go:build darwin || linux

package capacity

import (
	"math"
	"syscall"
)

func available(path string) (uint64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, err
	}
	if stat.Bsize <= 0 {
		return 0, syscall.EINVAL
	}
	block := uint64(stat.Bsize)
	if stat.Bavail > math.MaxUint64/block {
		return math.MaxUint64, nil
	}
	return stat.Bavail * block, nil
}
