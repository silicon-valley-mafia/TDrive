//go:build windows

package memorylimit

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

type memoryStatusEx struct {
	length               uint32
	memoryLoad           uint32
	totalPhys            uint64
	availablePhys        uint64
	totalPageFile        uint64
	availablePageFile    uint64
	totalVirtual         uint64
	availableVirtual     uint64
	availableExtendedVirtual uint64
}

var globalMemoryStatusEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

func DetectPhysicalRAM() (uint64, error) {
	if err := globalMemoryStatusEx.Find(); err != nil {
		return 0, fmt.Errorf("query physical memory: %w", err)
	}
	status := memoryStatusEx{length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	result, _, callErr := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status)))
	if result == 0 {
		if callErr != windows.ERROR_SUCCESS {
			return 0, fmt.Errorf("query physical memory: %w", callErr)
		}
		return 0, fmt.Errorf("query physical memory: GlobalMemoryStatusEx failed")
	}
	if status.totalPhys == 0 {
		return 0, fmt.Errorf("query physical memory: system reported zero bytes")
	}
	return status.totalPhys, nil
}
