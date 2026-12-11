package app

import (
	"context"
	"errors"
	"path"
	"strings"

	"TDrive/backend"
	fileservice "TDrive/backend/services/file"
)

// BeginURLImportBatchFor starts an acquisition batch sized for itemCount
// queued items. Up to 20 items it is the ordinary 8 GiB URL batch; larger
// Internet Archive selections get up to 1000 items and 64 GiB. Files are
// still acquired one at a time and every per-file cap still applies.
func (a *App) BeginURLImportBatchFor(itemCount int) (string, error) {
	maxItems, maxBytes := urlImportBatchMaxItems, urlImportBatchMaxBytes
	if itemCount > urlImportBatchMaxItems {
		maxItems = min(itemCount, archiveImportBatchMaxItems)
		maxBytes = archiveImportBatchMaxBytes
	}
	batchID, previousID, err := a.urlImportBatchBudget.replaceWithLimits(a.appContext(), maxItems, maxBytes)
	if err != nil {
		return "", err
	}
	if previousID != "" {
		a.browserFileImports.abortBatch(previousID)
	}
	return batchID, nil
}

// ResolveArchiveItem lists one Internet Archive item for a collection review.
// Like ResolveURLImports it runs inside the review's preflight session.
func (a *App) ResolveArchiveItem(identifier string, expectedChannelID int64, preflightID string) (fileservice.URLImportArchive, error) {
	if expectedChannelID == 0 || a.ActiveChannelID() != expectedChannelID {
		return fileservice.URLImportArchive{}, errors.New("upload destination changed")
	}
	preflightCtx, err := a.urlImportPreflightSessions.contextFor(preflightID)
	if err != nil {
		return fileservice.URLImportArchive{}, err
	}
	return fileservice.NewURLDownloader().ResolveArchiveItem(preflightCtx, strings.TrimSpace(identifier))
}

// ImportArchiveFileToDriveFS imports one reviewed Internet Archive file. The
// backend re-reads the item manifest, refuses an entry that disappeared or
// changed size/checksum since review, downloads it through the URL policy
// client, verifies it, and hands it to the same upload path as any URL import.
// name is the reviewed TDrive file name (collision-free within its folder);
// an empty name keeps the item's own file name.
func (a *App) ImportArchiveFileToDriveFS(identifier, entryPath string, expectedSize int64, expectedMD5, name, parentID string, encrypt bool, expectedChannelID int64, batchID string) UploadResult {
	label := "https://archive.org/download/" + identifier + "/" + entryPath
	return a.importURLSource(label, parentID, encrypt, expectedChannelID, batchID, func(ctx context.Context, downloader *fileservice.URLDownloader, cacheDir string, progress func(int64, int64)) (fileservice.URLDownloadResult, error) {
		result, err := downloader.AcquireArchiveFile(ctx, identifier, entryPath, expectedSize, expectedMD5, cacheDir, progress)
		if err == nil && strings.TrimSpace(name) != "" {
			result.Name = fileservice.SafeURLImportDisplayName(path.Base(strings.ReplaceAll(name, "\\", "/")))
		}
		return result, err
	})
}

// CreateImportFolderForDrive creates a destination folder for an import. A
// name already used by a sibling becomes "name (2)", "name (3)" and so on, so
// an import never merges into or fails on an existing folder.
func (a *App) CreateImportFolderForDrive(name string, parentID string, expectedChannelID int64) (backend.Folder, error) {
	if expectedChannelID == 0 || a.ActiveChannelID() != expectedChannelID {
		return backend.Folder{}, errors.New("upload destination changed; switch back to the original drive before creating this folder")
	}
	name = fileservice.SafeURLImportDisplayName(path.Base(strings.ReplaceAll(name, "\\", "/")))
	svc, err := a.requireFolderService()
	if err != nil {
		return backend.Folder{}, err
	}
	folder, err := svc.CreateUniqueContext(a.appContext(), expectedChannelID, name, parentID)
	if err != nil {
		return backend.Folder{}, err
	}
	return backend.Folder{ID: folder.ID, Name: folder.Name, ParentID: folder.ParentID}, nil
}
