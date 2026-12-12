//go:build linux || android

package memorylimit

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func DetectPhysicalRAM() (uint64, error) {
	var info unix.Sysinfo_t
	if err := unix.Sysinfo(&info); err != nil {
		return 0, fmt.Errorf("query physical memory: %w", err)
	}
	total := uint64(info.Totalram)
	unit := uint64(info.Unit)
	if total == 0 || unit == 0 || total > ^uint64(0)/unit {
		return 0, fmt.Errorf("query physical memory: invalid sysinfo result")
	}
	return total * unit, nil
}
