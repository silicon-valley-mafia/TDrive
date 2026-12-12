//go:build !unix && !windows

package file

import "errors"

func availableDiskSpace(string) (uint64, error) {
	return 0, errors.New("free cache space checks are unsupported on this platform")
}
