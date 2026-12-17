package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// fileServer serves a site's public directory, before the site knows the
// address, so tests can give a site several.
func fileServer(t *testing.T, s *Site) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.FileServer(http.Dir(s.path("public"))))
	t.Cleanup(srv.Close)
	return srv
}

// witnessedSite returns a served site whose log names a served witness
// that has agreed to witness it and has polled it once.
func witnessedSite(t *testing.T) (site, witness *Site) {
	t.Helper()
	witness = newTestSite(t)
	serve(t, witness)
	site = &Site{Dir: t.TempDir(), Config: Config{Name: "Witnessed", URL: "http://localhost:9"}}
	if err := site.incept([]Edge{{Name: witness.Name, ID: witness.ID, URL: witness.URL}}); err != nil {
		t.Fatal(err)
	}
	serve(t, site)
	witness.Witnessing = []Edge{{Name: site.Name, ID: site.ID, URL: site.URL}}
	poll(t, witness)
	return site, witness
}

func poll(t *testing.T, witness *Site) {
	t.Helper()
	if err := witness.crawl(3); err != nil {
		t.Fatal(err)
	}
}

func copySite(t *testing.T, s *Site) *Site {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(s.Dir)); err != nil {
		t.Fatal(err)
	}
	c, err := loadSite(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// A crawler meeting a site for the first time refuses a stale log that its
// witnesses have seen past.
func TestWitnessRefusesStaleLog(t *testing.T) {
	site, witness := witnessedSite(t)
	thief := copySite(t, site)
	if err := site.rotate(false, nil); err != nil {
		t.Fatal(err)
	}
	if err := site.build(); err != nil {
		t.Fatal(err)
	}
	poll(t, witness)
	serve(t, thief)

	newcomer := newTestSite(t)
	newcomer.Follows = []Edge{{Name: site.Name, ID: site.ID, URL: thief.URL}}
	if e := crawlEntry(t, newcomer, site.ID); e != nil {
		t.Fatalf("stale log accepted on first contact: event %d", e.Seq)
	}
	newcomer.Follows = []Edge{{Name: site.Name, ID: site.ID, URL: site.URL}}
	if e := crawlEntry(t, newcomer, site.ID); e == nil || e.Seq != 1 || e.Unwitnessed {
		t.Fatalf("current log not accepted as witnessed: %+v", e)
	}
}

// A site whose main address dies is found again through its witnesses,
// who followed the move through its surviving mirror, and the follow moves.
func TestMovedSiteFoundThroughWitnesses(t *testing.T) {
	site, witness := witnessedSite(t)
	mirror, next := fileServer(t, site), fileServer(t, site)
	site.Mirrors = []string{mirror.URL}
	if err := site.build(); err != nil {
		t.Fatal(err)
	}
	poll(t, witness)
	follower := newTestSite(t)
	follower.Follows = []Edge{{Name: site.Name, ID: site.ID, URL: site.URL}}
	if crawlEntry(t, follower, site.ID) == nil {
		t.Fatal("site not found before the move")
	}

	old := site.URL
	site.URL = next.URL
	if err := site.build(); err != nil {
		t.Fatal(err)
	}
	// The old address now serves a manifest that no longer lists it, so
	// it no longer counts for the site.
	poll(t, witness)
	follower.Follows[0].URL = "http://127.0.0.1:1" // the old host is gone
	if e := crawlEntry(t, follower, site.ID); e == nil || e.URL != next.URL {
		t.Fatalf("moved site not found: %+v", e)
	}
	if got := follower.Follows[0].URL; got != next.URL {
		t.Fatalf("follow left at %s, want %s (was %s)", got, next.URL, old)
	}
}

// A follow doesn't move to an address that only another site advertises.
func TestMoveNeedsWitness(t *testing.T) {
	site := newTestSite(t)
	serve(t, site)
	other := newTestSite(t)
	other.Follows = []Edge{{Name: site.Name, ID: site.ID, URL: site.URL}}
	serve(t, other)
	follower := newTestSite(t)
	follower.Follows = []Edge{
		{Name: site.Name, ID: site.ID, URL: "http://127.0.0.1:1"},
		{Name: other.Name, ID: other.ID, URL: other.URL},
	}
	if crawlEntry(t, follower, site.ID) == nil {
		t.Fatal("site not reached through the other site's edge")
	}
	if got := follower.Follows[0].URL; got != "http://127.0.0.1:1" {
		t.Fatalf("follow moved to %s without a witness", got)
	}
}

// A manifest numbered high under a since-rotated key, as a thief holding
// the old key could publish, doesn't lock out the owner's later manifests.
func TestManifestAfterRotation(t *testing.T) {
	site := newTestSite(t)
	serve(t, site)
	crawler := newTestSite(t)
	crawler.Follows = []Edge{{Name: site.Name, ID: site.ID, URL: site.URL}}
	owner := site.ManifestSeq
	site.ManifestSeq = 998
	if err := site.build(); err != nil {
		t.Fatal(err)
	}
	if e := crawlEntry(t, crawler, site.ID); e == nil || e.ManifestSeq != 999 {
		t.Fatalf("thief's manifest not recorded: %+v", e)
	}
	site.ManifestSeq = owner
	if err := site.rotate(false, nil); err != nil {
		t.Fatal(err)
	}
	if err := site.build(); err != nil {
		t.Fatal(err)
	}
	if e := crawlEntry(t, crawler, site.ID); e == nil || e.Seq != 1 {
		t.Fatalf("owner's manifest after rotation refused: %+v", e)
	}
}

// A receipt must hold a log and manifest that belong together, so a
// witness can't pair one site's log with a manifest it made up.
func TestReceiptMustBeConsistent(t *testing.T) {
	site, other := newTestSite(t), newTestSite(t)
	for _, s := range []*Site{site, other} {
		if err := s.build(); err != nil {
			t.Fatal(err)
		}
	}
	read := func(s *Site, p string) []byte {
		b, err := os.ReadFile(s.path("public", p))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	good := Receipt{Site: site.ID, KEL: read(site, kelPath), Manifest: read(site, manifestPath)}
	if _, err := good.open(); err != nil {
		t.Fatalf("consistent receipt refused: %v", err)
	}
	bad := good
	bad.Manifest = read(other, manifestPath)
	if _, err := bad.open(); err == nil {
		t.Fatal("receipt pairing one site's log with another's manifest accepted")
	}
}
