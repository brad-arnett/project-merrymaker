package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func newTestSite(t *testing.T) *Site {
	t.Helper()
	s := &Site{Dir: t.TempDir(), Config: Config{Name: "Test", URL: "http://localhost:9"}}
	if err := s.incept(nil); err != nil {
		t.Fatal(err)
	}
	return s
}

func mustReplay(t *testing.T, s *Site) (*keyState, []json.RawMessage) {
	t.Helper()
	events, err := s.loadKEL()
	if err != nil {
		t.Fatal(err)
	}
	st, err := replay(events)
	if err != nil {
		t.Fatal(err)
	}
	return st, events
}

func TestRotationKeepsIdentity(t *testing.T) {
	s := newTestSite(t)
	id, key := s.ID, s.Key
	for range 3 {
		if err := s.rotate(false, nil); err != nil {
			t.Fatal(err)
		}
	}
	st, _ := mustReplay(t, s)
	if st.ID != id || s.ID != id {
		t.Fatalf("identity changed: %s -> %s", id, st.ID)
	}
	if st.Seq != 3 || st.SiteKey != s.Key || s.Key == key {
		t.Fatalf("unexpected state after rotations: seq %d", st.Seq)
	}
}

// A thief holding the current site key signs a rotation to a key of their
// own. Verifiers must reject it because the rotator was never committed.
func TestStolenSiteKeyCannotRotate(t *testing.T) {
	s := newTestSite(t)
	st, events := mustReplay(t, s)
	stolen, err := s.siteKey()
	if err != nil {
		t.Fatal(err)
	}
	thiefPub, _, _ := genKey()
	next, _ := keyDigest(thiefPub)
	forged := Event{
		Seq: 1, Type: "rotation", Prev: st.Digests[0],
		Rotator: s.Key, SiteKey: thiefPub, Next: next, Date: time.Now().UTC(),
	}
	data, err := sign(stolen, forged)
	if err != nil {
		t.Fatal(err)
	}
	_, err = replay(append(events, data))
	if err == nil || !strings.Contains(err.Error(), "not committed in advance") {
		t.Fatalf("forged rotation accepted or wrong error: %v", err)
	}
}

func TestTamperedEventRejected(t *testing.T) {
	s := newTestSite(t)
	if err := s.rotate(false, nil); err != nil {
		t.Fatal(err)
	}
	_, events := mustReplay(t, s)
	events[1] = json.RawMessage(strings.Replace(string(events[1]), `"seq": 1`, `"seq":  1`, 1))
	if _, err := replay(events); err == nil {
		t.Fatal("tampered event accepted")
	}
}

func TestCheckHistory(t *testing.T) {
	s := newTestSite(t)
	old, _ := mustReplay(t, s)
	if err := s.rotate(false, nil); err != nil {
		t.Fatal(err)
	}
	cur, _ := mustReplay(t, s)
	seen := &Entry{Seq: cur.Seq, Last: cur.Digests[cur.Seq]}
	if err := checkHistory(seen, cur); err != nil {
		t.Fatalf("current log refused: %v", err)
	}
	if err := checkHistory(seen, old); err == nil {
		t.Fatal("stale log accepted")
	}
	// A different site's log stands in for a fork at the same position.
	other, _ := mustReplay(t, newTestSite(t))
	if err := checkHistory(&Entry{Seq: 0, Last: cur.Digests[0]}, other); err == nil {
		t.Fatal("forked log accepted")
	}
}

// One recovery sheet covers every rotation: the seed on disk never changes,
// and each rotation uses the next key derived from it.
func TestRecoverySheetSurvivesRotation(t *testing.T) {
	s := newTestSite(t)
	sheet, err := loadSeed(s.path("keys", "recovery.key"))
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := s.rotate(false, nil); err != nil {
			t.Fatal(err)
		}
	}
	after, err := loadSeed(s.path("keys", "recovery.key"))
	if err != nil {
		t.Fatal(err)
	}
	if string(sheet) != string(after) {
		t.Fatal("rotation replaced the recovery sheet")
	}
	mustReplay(t, s)
}

// A sheet that may have been seen can be replaced; the old one then no
// longer rotates.
func TestNewRecoveryReplacesSheet(t *testing.T) {
	s := newTestSite(t)
	old, err := loadSeed(s.path("keys", "recovery.key"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.rotate(true, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.rotate(false, nil); err != nil {
		t.Fatalf("new sheet does not rotate: %v", err)
	}
	if err := writeSeed(s.path("keys", "recovery.key"), old); err != nil {
		t.Fatal(err)
	}
	if err := s.rotate(false, nil); err == nil {
		t.Fatal("replaced sheet still rotates")
	}
}
