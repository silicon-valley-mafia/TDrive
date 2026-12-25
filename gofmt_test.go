package main

import (
	"bytes"
	"go/format"
	"os"
	"path/filepath"
	"runtime"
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
				sourceLines := bytes.Split(source, []byte("\n"))
				formattedLines := bytes.Split(formatted, []byte("\n"))
				lineCount := min(len(sourceLines), len(formattedLines))
				for line := 0; line < lineCount; line++ {
					if bytes.Equal(sourceLines[line], formattedLines[line]) {
						continue
					}
					start := max(line-2, 0)
					sourceEnd := min(line+4, len(sourceLines))
					formattedEnd := min(line+4, len(formattedLines))
					t.Logf("formatter toolchain: %s", runtime.Version())
					t.Logf("%s first mismatch line %d: source=%q gofmt=%q", relativePath, line+1, sourceLines[line], formattedLines[line])
					t.Logf("%s source lines %d-%d:\n%s", relativePath, start+1, sourceEnd, bytes.Join(sourceLines[start:sourceEnd], []byte("\n")))
					t.Logf("%s gofmt lines %d-%d:\n%s", relativePath, start+1, formattedEnd, bytes.Join(formattedLines[start:formattedEnd], []byte("\n")))
					break
				}
				t.Fatalf("%s is not gofmt-clean", relativePath)
			}
		})
	}
}
