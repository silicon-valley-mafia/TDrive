package main

import (
	"bytes"
	"go/format"
	"os"
	"path/filepath"
	"testing"
)

func TestReviewedGoFilesRemainGofmtClean(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("resolve repository root: %v", err)
	}

	paths := []string{
		"backend/memorylimit/limit.go",
		"backend/datadir/cache_location.go",
		"internal/app/cache_location.go",
		"backend/datadir/cache_cleanup.go",
		"backend/services/file/service.go",
	}
	for _, relativePath := range paths {
		relativePath := relativePath
		t.Run(relativePath, func(t *testing.T) {
			source, err := os.ReadFile(filepath.Join(root, relativePath))
			if err != nil {
				t.Fatalf("read %s: %v", relativePath, err)
			}
			formatted, err := format.Source(source)
			if err != nil {
				t.Fatalf("format %s: %v", relativePath, err)
			}
			if !bytes.Equal(source, formatted) {
				t.Fatalf("%s is not gofmt-clean", relativePath)
			}
		})
	}
}
