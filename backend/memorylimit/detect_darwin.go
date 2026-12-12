//go:build darwin || ios

package memorylimit

import (
	"encoding/binary"
	"fmt"

	"golang.org/x/sys/unix"
)

func DetectPhysicalRAM() (uint64, error) {
	value, err := unix.Sysctl("hw.memsize")
	if err != nil {
		return 0, fmt.Errorf("query physical memory: %w", err)
	}
	if len(value) != 8 {
		return 0, fmt.Errorf("query physical memory: unexpected hw.memsize size %d", len(value))
	}
	return binary.NativeEndian.Uint64([]byte(value)), nil
}
