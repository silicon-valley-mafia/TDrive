package daemon

import (
	"strings"
	"testing"

	readservice "TDrive/backend/services/read"
)

func TestUniqueChildFolderPicksTheOnlyMatch(t *testing.T) {
	folders := []readservice.Folder{
		{ID: "d:docs", Name: "Docs"},
		{ID: "d:photos", Name: "Photos"},
	}
	got, err := uniqueChildFolder(folders, "Photos", "/Media")
	if err != nil {
		t.Fatalf("uniqueChildFolder: %v", err)
	}
	if got == nil || got.ID != "d:photos" || got.Path != "/Media/Photos" || got.Type != "folder" {
		t.Fatalf("uniqueChildFolder = %+v, want d:photos at /Media/Photos", got)
	}
}

func TestUniqueChildFolderMissingIsNil(t *testing.T) {
	got, err := uniqueChildFolder([]readservice.Folder{{ID: "d:docs", Name: "Docs"}}, "Photos", "/")
	if err != nil || got != nil {
		t.Fatalf("uniqueChildFolder = %+v, %v; want nil, nil", got, err)
	}
}

func TestUniqueChildFolderRefusesDuplicateSiblings(t *testing.T) {
	folders := []readservice.Folder{
		{ID: "d:first", Name: "Photos"},
		{ID: "d:second", Name: "Photos"},
	}
	got, err := uniqueChildFolder(folders, "Photos", "/")
	if err == nil {
		t.Fatalf("uniqueChildFolder = %+v, want an ambiguity error", got)
	}
	if !strings.Contains(err.Error(), "ambiguous") || !strings.Contains(err.Error(), "/Photos") {
		t.Fatalf("error = %q, want it to name the ambiguous folder", err)
	}
}
