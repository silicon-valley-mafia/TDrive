//go:build (darwin || ios) && cgo

package thumbnail

/*
#cgo LDFLAGS: -framework CoreFoundation -framework CoreGraphics -framework ImageIO
#include <stdlib.h>
#include <stdint.h>
int tdrive_image_thumbnail(const char *path, int edge, void **bytes, size_t *length);
int tdrive_image_thumbnail_data(const void *input, size_t count, int edge, void **bytes, size_t *length);
int tdrive_image_dimensions(const char *path, uint64_t *width, uint64_t *height, int *sampled);
int tdrive_image_dimensions_data(const void *input, size_t count, uint64_t *width, uint64_t *height, int *sampled);
*/
import "C"

import "unsafe"

func nativeImageDimensionsLocal(path string) (int, int, bool, bool, error) {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	var width, height C.uint64_t
	var sampled C.int
	code := C.tdrive_image_dimensions(name, &width, &height, &sampled)
	return nativeDimensionsResult(code, width, height, sampled != 0)
}

func nativeImageDimensionsBytes(input []byte) (int, int, bool, bool, error) {
	if len(input) == 0 {
		return 0, 0, false, false, nil
	}
	var width, height C.uint64_t
	var sampled C.int
	code := C.tdrive_image_dimensions_data(unsafe.Pointer(&input[0]), C.size_t(len(input)), &width, &height, &sampled)
	return nativeDimensionsResult(code, width, height, sampled != 0)
}

func nativeDimensionsResult(code C.int, width, height C.uint64_t, sampled bool) (int, int, bool, bool, error) {
	if code == 2 {
		return 0, 0, true, sampled, ErrTooLarge
	}
	if code != 0 {
		return 0, 0, false, false, nil
	}
	if width == 0 || height == 0 || width > C.uint64_t(maxNativeSourcePixels)/height {
		return 0, 0, true, sampled, ErrTooLarge
	}
	return int(width), int(height), true, sampled, nil
}

func generateNativeLocal(path string, edge int) ([]byte, bool, error) {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	var data unsafe.Pointer
	var size C.size_t
	code := C.tdrive_image_thumbnail(name, C.int(edge), &data, &size)
	return nativeImageResult(code, data, size)
}

func generateNativeBytes(input []byte, edge int) ([]byte, bool, error) {
	if len(input) == 0 {
		return nil, true, ErrUnsupported
	}
	var data unsafe.Pointer
	var size C.size_t
	code := C.tdrive_image_thumbnail_data(unsafe.Pointer(&input[0]), C.size_t(len(input)), C.int(edge), &data, &size)
	return nativeImageResult(code, data, size)
}

func nativeImageResult(code C.int, data unsafe.Pointer, size C.size_t) ([]byte, bool, error) {
	if code == 2 {
		return nil, true, ErrTooLarge
	}
	if code != 0 {
		return nil, true, ErrUnsupported
	}
	defer func() { clear(unsafe.Slice((*byte)(data), int(size))); C.free(data) }()
	return C.GoBytes(data, C.int(size)), true, nil
}
