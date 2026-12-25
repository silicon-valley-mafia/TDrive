package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestTransferCompletionKeepsReplacementCancellable(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind transferKind
	}{
		{"upload", uploadTransfer},
		{"download", downloadTransfer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{ctx: t.Context()}
			first, finishFirst := app.transfers.begin(t.Context(), tc.kind)
			second, finishSecond := app.transfers.begin(t.Context(), tc.kind)
			defer finishSecond()
			if first.Err() == nil {
				t.Fatal("replacement did not cancel previous transfer")
			}
			finishFirst()
			if !app.transfers.keepAwake {
				t.Fatal("previous completion released replacement's awake lease")
			}
			if tc.kind == uploadTransfer {
				app.CancelUpload()
			} else {
				app.CancelDownload()
			}
			if second.Err() == nil {
				t.Fatal("previous completion removed replacement's cancellation handle")
			}
			finishSecond()
			if app.transfers.keepAwake {
				t.Fatal("completed transfers retained awake lease")
			}
		})
	}
}

func TestTransferDirectionsHaveIndependentLifetimes(t *testing.T) {
	var state transferState
	upload, finishUpload := state.begin(t.Context(), uploadTransfer)
	defer finishUpload()
	download, finishDownload := state.begin(t.Context(), downloadTransfer)
	defer finishDownload()
	finishUpload()
	if upload.Err() == nil || download.Err() != nil {
		t.Fatalf("upload=%v download=%v; completion must release only its own context", upload.Err(), download.Err())
	}
	if !state.keepAwake {
		t.Fatal("download lost awake lease when upload completed")
	}
	finishDownload()
	if state.keepAwake {
		t.Fatal("final completion retained awake lease")
	}
}

func TestResumeUploadDoesNotReplaceActiveBatch(t *testing.T) {
	var state transferState
	active, finish := state.begin(t.Context(), uploadTransfer)
	defer finish()
	if _, cleanup, err := state.resumeUpload(t.Context()); err == nil {
		cleanup()
		t.Fatal("resume replaced an active upload")
	}
	if active.Err() != nil {
		t.Fatal("rejected resume canceled active upload")
	}
	finish()
	resumed, cleanup, err := state.resumeUpload(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	state.cancel(uploadTransfer)
	if resumed.Err() == nil {
		t.Fatal("resumed upload cannot be canceled")
	}
}

func TestTransferConcurrentCompletionAndCancellation(t *testing.T) {
	var state transferState
	var workers sync.WaitGroup
	for range 32 {
		workers.Go(func() {
			ctx, finish := state.begin(t.Context(), uploadTransfer)
			defer finish()
			state.cancel(uploadTransfer)
			finish()
			if ctx.Err() == nil {
				t.Error("finished transfer context remained live")
			}
		})
	}
	workers.Wait()
	if state.keepAwake {
		t.Fatal("completed workers retained awake lease")
	}
}

func TestStopAndWaitCancelsAndDrainsEveryTransferGeneration(t *testing.T) {
	var state transferState
	first, finishFirst := state.begin(t.Context(), uploadTransfer)
	second, finishSecond := state.begin(t.Context(), uploadTransfer)
	download, finishDownload, err := state.beginDownload(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	stopCtx, cancelStop := context.WithTimeout(context.Background(), time.Second)
	defer cancelStop()
	stopped := make(chan struct{})
	var resume func()
	var stopErr error
	go func() {
		resume, stopErr = state.stopAndWait(stopCtx)
		close(stopped)
	}()

	for name, ctx := range map[string]context.Context{"superseded upload": first, "active upload": second, "download": download} {
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
			t.Fatalf("%s was not canceled for logout", name)
		}
	}

	rejected, finishRejected := state.begin(t.Context(), uploadTransfer)
	defer finishRejected()
	if rejected.Err() == nil {
		t.Fatal("logout stop gate admitted a new upload")
	}
	if _, _, err := state.beginDownload(t.Context()); !errors.Is(err, errTransferStopping) {
		t.Fatalf("download during logout = %v, want errTransferStopping", err)
	}
	if _, _, err := state.resumeUpload(t.Context()); !errors.Is(err, errTransferStopping) {
		t.Fatalf("resumable upload during logout = %v, want errTransferStopping", err)
	}

	finishSecond()
	finishDownload()
	select {
	case <-stopped:
		t.Fatal("logout drain returned while a superseded transfer was still cleaning up")
	case <-time.After(25 * time.Millisecond):
	}
	finishFirst()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("logout drain did not finish after every transfer exited")
	}
	if stopErr != nil {
		t.Fatal(stopErr)
	}

	rejected, finishRejectedAgain := state.begin(t.Context(), uploadTransfer)
	defer finishRejectedAgain()
	if rejected.Err() == nil {
		t.Fatal("transfer admission reopened before the caller released the logout gate")
	}
	resume()
	reopened, finishReopened := state.begin(t.Context(), uploadTransfer)
	defer finishReopened()
	if reopened.Err() != nil {
		t.Fatalf("transfer admission stayed closed after failed-logout release: %v", reopened.Err())
	}
}

func TestStopAndWaitJoinsAnExistingDrain(t *testing.T) {
	var state transferState
	active, finish := state.begin(t.Context(), uploadTransfer)

	firstDone := make(chan struct{})
	var firstResume func()
	var firstErr error
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		firstResume, firstErr = state.stopAndWait(ctx)
		close(firstDone)
	}()
	select {
	case <-active.Done():
	case <-time.After(time.Second):
		t.Fatal("first drain did not cancel the active upload")
	}

	secondDone := make(chan struct{})
	var secondErr error
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, secondErr = state.stopAndWait(ctx)
		close(secondDone)
	}()
	select {
	case <-secondDone:
		t.Fatal("second shutdown returned before the existing transfer drain finished")
	case <-time.After(25 * time.Millisecond):
	}

	finish()
	select {
	case <-firstDone:
	case <-time.After(time.Second):
		t.Fatal("first drain did not finish after the upload exited")
	}
	select {
	case <-secondDone:
	case <-time.After(time.Second):
		t.Fatal("second shutdown did not join the existing drain")
	}
	if firstErr != nil {
		t.Fatal(firstErr)
	}
	if !errors.Is(secondErr, errTransferStopping) {
		t.Fatalf("second stopAndWait error = %v, want errTransferStopping", secondErr)
	}
	if firstResume == nil {
		t.Fatal("first drain did not return its admission release")
	}
	firstResume()
}

func TestStopAndWaitTimeoutReopensAdmission(t *testing.T) {
	var state transferState
	_, finish := state.begin(t.Context(), uploadTransfer)
	defer finish()

	waitCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := state.stopAndWait(waitCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stopAndWait error = %v, want context deadline", err)
	}

	reopened, finishReopened := state.begin(t.Context(), uploadTransfer)
	defer finishReopened()
	if reopened.Err() != nil {
		t.Fatalf("timed-out logout left transfer admission closed: %v", reopened.Err())
	}
}

func TestPickerSourcesSurviveLaterQueuedSelectionsAndAreConsumedOnce(t *testing.T) {
	var state transferState
	state.rememberPickerSources([]string{"old", "selected"})
	if !state.takePickerSource("selected") || state.takePickerSource("selected") {
		t.Fatal("picker copy must be consumable exactly once")
	}
	state.rememberPickerSources([]string{"new"})
	if !state.takePickerSource("old") || !state.takePickerSource("new") {
		t.Fatal("new selection lost ownership of a waiting picker copy")
	}
}
