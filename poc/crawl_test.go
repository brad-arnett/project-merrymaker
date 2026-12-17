package main

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"sync/atomic"
	"testing"
)

// serve publishes s on a local test server, at the address its manifest names.
func serve(t *testing.T, s *Site) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.FileServer(http.Dir(s.path("public"))))
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	if err := s.build(); err != nil {
		t.Fatal(err)
	}
	return srv
}

func crawlEntry(t *testing.T, s *Site, id string) *Entry {
	t.Helper()
	if err := s.crawl(3); err != nil {
		t.Fatal(err)
	}
	d, err := s.loadDirectory()
	if err != nil {
		t.Fatal(err)
	}
	return d.byID(id)
}

func TestOriginURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://Example.com":    "https://example.com",
		"https://example.com/":   "https://example.com",
		"http://localhost:8081/": "http://localhost:8081",
	} {
		if got, err := originURL(in); err != nil || got != want {
			t.Errorf("originURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{
		"https://host.com/alice", "https://host.com/?x=1", "https://u@host.com",
		"https://host.com/#x", "ftp://host.com", "host.com",
	} {
		if _, err := originURL(in); err == nil {
			t.Errorf("originURL(%q) accepted", in)
		}
	}
}

func TestPublicAddr(t *testing.T) {
	for _, a := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.1", "169.254.169.254", "100.64.0.1", "::1", "fd00::1", "::ffff:127.0.0.1", "0.0.0.0"} {
		if publicAddr(netip.MustParseAddr(a)) {
			t.Errorf("%s treated as public", a)
		}
	}
	if !publicAddr(netip.MustParseAddr("93.184.215.14")) {
		t.Error("public address refused")
	}
	if localSite("https://example.com") || !localSite("http://localhost:8081") || !localSite("http://127.0.0.1:9") {
		t.Error("localSite misjudged")
	}
}

// A host serving an older manifest than one already seen is refused, and
// the refusal doesn't erase what was seen.
func TestManifestRollbackRefused(t *testing.T) {
	other := newTestSite(t)
	serve(t, other)
	manifest := other.path("public", manifestPath)
	old, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.build(); err != nil {
		t.Fatal(err)
	}
	me := newTestSite(t)
	me.Follows = []Edge{{Name: other.Name, ID: other.ID, URL: other.URL}}
	if e := crawlEntry(t, me, other.ID); e == nil || e.ManifestSeq != other.ManifestSeq {
		t.Fatalf("current manifest not recorded: %+v", e)
	}
	if err := os.WriteFile(manifest, old, 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		e := crawlEntry(t, me, other.ID)
		if e == nil || e.ManifestSeq != other.ManifestSeq {
			t.Fatalf("rolled-back manifest accepted or history lost: %+v", e)
		}
	}
}

// Whoever takes over an old address gets nothing from edges that named
// the previous owner: no entry, and no crawl of its own follows.
func TestTakeoverSkipped(t *testing.T) {
	friend := newTestSite(t)
	serve(t, friend)
	squatter := newTestSite(t)
	squatter.Follows = []Edge{{Name: friend.Name, ID: friend.ID, URL: friend.URL}}
	serve(t, squatter)
	me := newTestSite(t)
	me.Follows = []Edge{{Name: "Dave", ID: "someone-else", URL: squatter.URL}}
	if err := me.crawl(3); err != nil {
		t.Fatal(err)
	}
	d, err := me.loadDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Entries) != 0 {
		t.Fatalf("takeover leaked into the directory: %d entries", len(d.Entries))
	}
}

// Edges that vary the path or query string can't multiply requests to one
// origin, and a long follow list is cut off.
func TestCrawlFanoutLimited(t *testing.T) {
	var hits atomic.Int64
	victim := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.NotFound(w, r)
	}))
	defer victim.Close()
	evil := newTestSite(t)
	for i := range 2 * maxEdges {
		evil.Follows = append(evil.Follows,
			Edge{Name: "v", ID: string(rune('a' + i%26)), URL: victim.URL + "/?n=" + string(rune('a'+i%26))},
			Edge{Name: "v", ID: "x", URL: victim.URL},
			Edge{Name: "v", ID: "x", URL: victim.URL + "/"})
	}
	serve(t, evil)
	me := newTestSite(t)
	me.Follows = []Edge{{Name: evil.Name, ID: evil.ID, URL: evil.URL}}
	if err := me.crawl(3); err != nil {
		t.Fatal(err)
	}
	if n := hits.Load(); n != 1 {
		t.Fatalf("victim received %d requests; want 1", n)
	}
}
