package unit_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/sticker"
)

func TestStickerFoldAndTerms(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"Mèo":          "meo",
		"  ĐỈNH  nóc ": "dinh noc",
		"Cười XỈU":     "cuoi xiu",
		"cat":          "cat",
	} {
		if got := sticker.Fold(in); got != want {
			t.Errorf("Fold(%q)=%q want %q", in, got, want)
		}
	}
	if got := sticker.Terms("mèo mèo cười"); !slices.Equal(got, []string{"meo", "cuoi"}) {
		t.Fatalf("terms dedupe: %v", got)
	}
	if got := sticker.Terms("a b c d e f g h"); len(got) != 6 {
		t.Fatalf("terms are capped at 6: %v", got)
	}
}

// A sticker-only message needs no body and reaches the pipeline; a sticker
// with attachments is refused before any write; idempotent replays must carry
// the same sticker.
func TestSendStickerRules(t *testing.T) {
	t.Parallel()
	e := newM2Env(t)
	path := "/v1/channels/" + e.channel.String() + "/messages"
	st := uuid.Must(uuid.NewV7())

	cid := uuid.NewString()
	rec := e.do("alice", http.MethodPost, path, fmt.Sprintf(`{"client_message_id":%q,"body":"","sticker_id":%q}`, cid, st), nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("sticker-only send=%d %s", rec.Code, rec.Body.String())
	}
	if got := e.repo.sent[len(e.repo.sent)-1].StickerID; got == nil || *got != st {
		t.Fatalf("sticker id must reach the send pipeline: %v", got)
	}

	before := len(e.repo.sent)
	rec = e.do("alice", http.MethodPost, path,
		fmt.Sprintf(`{"client_message_id":%q,"body":"","sticker_id":%q,"attachment_ids":[%q]}`, uuid.NewString(), st, uuid.New()), nil)
	if rec.Code != http.StatusUnprocessableEntity || len(e.repo.sent) != before {
		t.Fatalf("sticker+attachments must be refused without a write: %d %s", rec.Code, rec.Body.String())
	}

	rec = e.do("alice", http.MethodPost, path, fmt.Sprintf(`{"client_message_id":%q,"body":"","sticker_id":"nope"}`, uuid.NewString()), nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad sticker id: %d", rec.Code)
	}

	rec = e.do("alice", http.MethodPost, path, fmt.Sprintf(`{"client_message_id":%q,"body":""}`, uuid.NewString()), nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty message without sticker must be refused: %d", rec.Code)
	}

	// Same client_message_id, different sticker → mismatch.
	rec = e.do("alice", http.MethodPost, path, fmt.Sprintf(`{"client_message_id":%q,"body":"","sticker_id":%q}`, cid, uuid.New()), nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("idempotency must compare the sticker: %d %s", rec.Code, rec.Body.String())
	}
}
