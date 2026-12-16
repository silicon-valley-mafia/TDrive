package sync

import (
	"testing"

	"TDrive/backend/tgclient"
)

func TestInitialScanSpoolKeepsMimeTypeAcrossLegacySchema(t *testing.T) {
	db, _, _ := newSyncEnv(t)
	db.SetMaxOpenConns(1)
	// A spool table left by an older build has no mime_type column.
	if _, err := db.Exec(`
		CREATE TABLE initial_scan_spool (
			channel_id    INTEGER NOT NULL,
			msg_id        INTEGER NOT NULL,
			from_id       INTEGER NOT NULL,
			date          INTEGER NOT NULL,
			text          TEXT    NOT NULL,
			has_media     INTEGER NOT NULL,
			media_size    INTEGER NOT NULL,
			document_name TEXT    NOT NULL,
			PRIMARY KEY (channel_id, msg_id)
		)
	`); err != nil {
		t.Fatalf("create legacy spool: %v", err)
	}
	if err := ensureInitialScanSpool(db); err != nil {
		t.Fatalf("ensureInitialScanSpool: %v", err)
	}
	if err := ensureInitialScanSpool(db); err != nil {
		t.Fatalf("ensureInitialScanSpool again: %v", err)
	}
	page := []tgclient.HistoryMessage{{MsgID: 42, FromID: 7, Date: 1, HasMedia: true, MediaSize: 10, MimeType: "application/pdf"}}
	if err := spoolHistoryPage(db, testChan, page); err != nil {
		t.Fatalf("spoolHistoryPage: %v", err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	var got []tgclient.HistoryMessage
	if err := eachSpooledBatch(tx, testChan, func(batch []tgclient.HistoryMessage) error {
		got = append(got, batch...)
		return nil
	}); err != nil {
		t.Fatalf("eachSpooledBatch: %v", err)
	}
	if len(got) != 1 || got[0].MimeType != "application/pdf" {
		t.Fatalf("spooled = %+v, want the MIME type kept", got)
	}
	if name, want := tgclient.MediaName(got[0]), tgclient.MediaName(page[0]); name != want {
		t.Fatalf("spooled media name = %q, want %q as the incremental path names it", name, want)
	}
}
