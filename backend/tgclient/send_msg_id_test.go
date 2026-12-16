package tgclient

import (
	"errors"
	"testing"

	"github.com/gotd/td/tg"
)

func TestExtractMsgIDPrefersTheRandomIDMapping(t *testing.T) {
	t.Parallel()

	updates := &tg.Updates{Updates: []tg.UpdateClass{
		&tg.UpdateNewChannelMessage{Message: &tg.Message{ID: 7}},
		&tg.UpdateMessageID{ID: 42, RandomID: 99},
	}}
	if got := extractMsgID(updates, 99); got != 42 {
		t.Fatalf("extractMsgID = %d, want the mapped id 42", got)
	}

	unmapped := &tg.Updates{Updates: []tg.UpdateClass{
		&tg.UpdateMessageID{ID: 5, RandomID: 1},
		&tg.UpdateNewChannelMessage{Message: &tg.Message{ID: 7}},
	}}
	if got := extractMsgID(unmapped, 99); got != 7 {
		t.Fatalf("extractMsgID without a matching mapping = %d, want 7", got)
	}
}

func TestExtractMsgIDFallbackRefusesToGuess(t *testing.T) {
	t.Parallel()

	claimedFirst := &tg.Updates{Updates: []tg.UpdateClass{
		&tg.UpdateNewChannelMessage{Message: &tg.Message{ID: 5}},
		&tg.UpdateMessageID{ID: 5, RandomID: 1},
		&tg.UpdateNewChannelMessage{Message: &tg.Message{ID: 7}},
	}}
	if got := extractMsgID(claimedFirst, 99); got != 7 {
		t.Fatalf("extractMsgID skipping another send's message = %d, want 7", got)
	}

	ambiguous := &tg.Updates{Updates: []tg.UpdateClass{
		&tg.UpdateNewChannelMessage{Message: &tg.Message{ID: 7}},
		&tg.UpdateNewMessage{Message: &tg.Message{ID: 8}},
	}}
	if got := extractMsgID(ambiguous, 99); got != 0 {
		t.Fatalf("extractMsgID with two unmapped new messages = %d, want 0", got)
	}
	if _, err := requiredSendMsgID(ambiguous, 99, "send file"); !errors.Is(err, ErrSendOutcomeUnknown) {
		t.Fatalf("requiredSendMsgID with ambiguous updates err = %v, want unknown outcome", err)
	}

	repeated := &tg.UpdatesCombined{Updates: []tg.UpdateClass{
		&tg.UpdateNewChannelMessage{Message: &tg.Message{ID: 9}},
		&tg.UpdateNewChannelMessage{Message: &tg.Message{ID: 9}},
	}}
	if got := extractMsgID(repeated, 99); got != 9 {
		t.Fatalf("extractMsgID with one repeated new message = %d, want 9", got)
	}
}
