//go:build !linux && !android && !darwin && !ios && !windows

package memorylimit

import "errors"

func DetectPhysicalRAM() (uint64, error) {
	return 0, errors.New("physical memory detection is unsupported on this platform")
}
