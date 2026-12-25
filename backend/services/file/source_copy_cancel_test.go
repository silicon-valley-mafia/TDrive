package file

import (
	"bytes"
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"TDrive/backend/projection"
	"TDrive/backend/tgclient"
)

func TestCanceledCopyCleansBodyOfUnsentCommit(t *testing.T) {
	svc, telegram, deps := newSourceCopyFixture(t)
	failing := &commitFailingTelegram{sourceCopyTelegram: telegram, commitErr: errors.New("commit refused")}
	svc.TG = failing
	batch := projection.NewUploadUUID()
	results, err := svc.StartSourceCopies(t.Context(), personalChannelID, 7, "", []SourceCopyInput{sourceCopyTestInput()}, deps, batch)
	if err != nil || len(results) != 1 || results[0].Status != sourceCopyPending {
		t.Fatalf("refused commit = %+v, %v; want pending", results, err)
	}
	job, err := svc.loadSourceCopyJob(t.Context(), personalChannelID, 7, results[0].ID)
	if err != nil || job.Attempt != 1 || job.CommitID != 0 {
		t.Fatalf("job after refused commit = %+v, %v; want an attempt without a commit receipt", job, err)
	}
	if _, err := svc.CancelCopyOperation(t.Context(), 7, batch); err != nil {
		t.Fatal(err)
	}

	failing.commitErr = nil
	result, err := svc.RetrySourceCopy(t.Context(), personalChannelID, 7, results[0].ID, deps)
	if err != nil || result.Status != sourceCopyCanceled {
		t.Fatalf("cleanup after cancel = %+v, %v; want canceled", result, err)
	}
	deleted := telegram.DeletedBatches()
	if len(deleted) != 1 || len(deleted[0]) != 1 || deleted[0][0] != telegram.nextBodyID || len(telegram.SentControls()) != 0 {
		t.Fatalf("deleted batches = %v, commits = %d; want only the destination body removed", deleted, len(telegram.SentControls()))
	}
}

func TestCanceledTransformCleansUnreceiptedUploadParts(t *testing.T) {
	svc, telegram, deps := newSourceCopyFixture(t)
	input := sourceCopyTestInput()
	input.Encryption = SourceCopyEncrypt
	jobs, err := svc.createSourceCopyJobs(t.Context(), personalChannelID, 7, "", []SourceCopyInput{input}, projection.NewUploadUUID())
	if err != nil || len(jobs) != 1 {
		t.Fatalf("create jobs = %+v, %v", jobs, err)
	}
	job := jobs[0]
	// An earlier attempt staged the body and sent its only part, then stopped
	// before the part's receipt was recorded.
	job.Stage, job.StageSHA256, job.StageSize = copyStageUploading, sha256Hex([]byte("sealed")), 5
	if err := svc.persistSourceCopyJob(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	peer, err := svc.Peers.ResolvePeer(t.Context(), personalChannelID)
	if err != nil {
		t.Fatal(err)
	}
	const partID = 300
	caption := projection.Format(projection.Op{Type: projection.OpFilePart, UploadUUID: job.bodyUUID(), PartIndex: 0, FileSize: 5})
	telegram.SeedHistory(tgclient.HistoryMessage{
		PeerKind: peer.PeerKind(), ChannelID: personalChannelID, MsgID: partID, FromID: 7, Outgoing: true, Text: caption,
		HasMedia: true, DocumentID: 555, DocumentName: "part.bin", MediaSize: 5,
	})
	worker, err := svc.newSourceCopyWorker(t.Context(), personalChannelID, 7, deps)
	if err != nil {
		t.Fatal(err)
	}

	stopped, _, err := worker.stopCanceledBodies(t.Context(), job)
	if err != nil || stopped.Result.Status != sourceCopyCanceled {
		t.Fatalf("canceled transform = %+v, %v; want canceled", stopped.Result, err)
	}
	deleted := telegram.DeletedBatches()
	if len(deleted) != 1 || len(deleted[0]) != 1 || deleted[0][0] != partID {
		t.Fatalf("deleted batches = %v, want the unreceipted part %d", deleted, partID)
	}
}

func TestVerifyCopyCiphertextStopsWhenCanceled(t *testing.T) {
	key := bytes.Repeat([]byte{9}, 32)
	plain := []byte("vault notes for the team")
	out, err := os.CreateTemp(t.TempDir(), "cipher-*")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if _, err := out.Write(sealCopyTestBody(t, key, plain)); err != nil {
		t.Fatal(err)
	}
	staged := copyPlaintext{size: int64(len(plain)), sha256: sha256Hex(plain)}
	if _, err := verifyCopyCiphertext(t.Context(), out, key, staged); err != nil {
		t.Fatalf("verify intact ciphertext = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := verifyCopyCiphertext(ctx, out, key, staged); err == nil {
		t.Fatal("canceled verification succeeded, want it to stop")
	}
}

func TestFolderCopyCancelStopsRemainingFolderCreates(t *testing.T) {
	svc, telegram, deps := newFolderCopyFixture(t)
	operationID := projection.NewUploadUUID()
	svc.CreateFolder = telegramFolderCreator(telegram, func(name string) error {
		if name == "Photos" {
			if _, err := svc.CancelCopyOperation(context.Background(), 7, operationID); err != nil {
				t.Errorf("cancel = %v", err)
			}
		}
		return nil
	})
	seedMyDriveCopyTree(t, svc, telegram)

	results, err := svc.StartFolderCopy(t.Context(), sharedChannelID, 7, "", myDriveCopyFolder(), "", deps, operationID)
	if err != nil || len(results) != 0 || telegram.bodyCalls != 0 {
		t.Fatalf("canceled start = %+v, %v, %d body sends; want no files", results, err, telegram.bodyCalls)
	}
	if got := folderCopyTree(t, svc, sharedChannelID); !slices.Equal(got, []string{"Photos/"}) {
		t.Fatalf("destination tree = %v, want only the folder created before the cancel", got)
	}
	op, err := svc.GetCopyOperation(t.Context(), 7, operationID)
	if err != nil || op.Stage != copyStageCanceled {
		t.Fatalf("canceled operation = %+v, %v; want canceled", op, err)
	}

	op, err = svc.RetryCopyOperation(t.Context(), 7, operationID, deps)
	if err != nil || op.FilesDone != 2 || op.Stage != copyStageDone {
		t.Fatalf("retried operation = %+v, %v; want both files saved", op, err)
	}
	want := []string{"Photos/", "Photos/Empty/", "Photos/Trips/", "Photos/Trips/beach.jpg", "Photos/cover.jpg"}
	if got := folderCopyTree(t, svc, sharedChannelID); !slices.Equal(got, want) {
		t.Fatalf("destination tree = %v, want %v", got, want)
	}
}

func TestFolderCopyResumeCountsFilesOfTheCurrentManifest(t *testing.T) {
	svc, telegram, deps := newFolderCopyFixture(t)
	create := telegramFolderCreator(telegram, nil)
	failed := false
	svc.CreateFolder = func(ctx context.Context, channelID int64, name, parentID string) (string, error) {
		if name == "Trips" && !failed {
			failed = true
			return "", errors.New("folder create refused")
		}
		return create(ctx, channelID, name, parentID)
	}
	seedMyDriveCopyTree(t, svc, telegram)
	operationID := projection.NewUploadUUID()
	if _, err := svc.StartFolderCopy(t.Context(), sharedChannelID, 7, "", myDriveCopyFolder(), "", deps, operationID); err == nil {
		t.Fatal("first attempt succeeded, want the folder create failure")
	}
	// The operation was recorded while the source still had a third file.
	if _, err := svc.DB.Exec(`UPDATE copy_operations SET files_total=3, bytes_total=20 WHERE id=?`, operationID); err != nil {
		t.Fatal(err)
	}

	op, err := svc.RetryCopyOperation(t.Context(), 7, operationID, deps)
	if err != nil || op.FilesTotal != 2 || op.FilesDone != 2 || op.FilesPending != 0 || op.BytesTotal != 11 ||
		op.Stage != copyStageDone || op.FinishedAt == 0 {
		t.Fatalf("resumed operation = %+v, %v; want the two current files done and the operation finished", op, err)
	}
}

// commitFailingTelegram refuses commit sends before they reach Telegram.
type commitFailingTelegram struct {
	*sourceCopyTelegram
	commitErr error
}

func (f *commitFailingTelegram) SendControlWithRandomID(ctx context.Context, peer tgclient.InputPeer, caption string, silent bool, randomID int64) (int64, error) {
	if f.commitErr != nil {
		return 0, f.commitErr
	}
	return f.sourceCopyTelegram.SendControlWithRandomID(ctx, peer, caption, silent, randomID)
}
