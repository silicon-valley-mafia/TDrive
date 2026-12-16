//go:build (!darwin && !ios && !android) || !cgo

package thumbnail

func generateNativeLocal(_ string, _ int) ([]byte, bool, error) {
	return nil, false, nil
}

func generateNativeBytes(_ []byte, _ int) ([]byte, bool, error) {
	return nil, false, nil
}

func nativeImageDimensionsLocal(_ string) (int, int, bool, bool, error) {
	return 0, 0, false, false, nil
}

func nativeImageDimensionsBytes(_ []byte) (int, int, bool, bool, error) {
	return 0, 0, false, false, nil
}
