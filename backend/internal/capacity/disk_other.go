//go:build !darwin && !linux && !windows

package capacity

import "errors"

func available(string) (uint64, error) {
	return 0, errors.ErrUnsupported
}
