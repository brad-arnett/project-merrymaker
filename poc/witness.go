package main

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// receiptDir is where a witness publishes its receipts, one per site.
const receiptDir = "/.well-known/merrymakers-witness/"

// Receipt is a witness's signed statement of the newest key log and
// manifest it has found for a site. It carries the signed documents
// themselves rather than their digests, so a witness can't claim an event
// or manifest the site never signed; the worst a dishonest witness can do
// is stay silent or report something old.
type Receipt struct {
	Site     string    `json:"site"`
	Witness  string    `json:"witness"`
	Date     time.Time `json:"date"`
	KEL      []byte    `json:"kel"`
	Manifest []byte    `json:"manifest"`
}

// witnessed is what a receipt establishes once its contents verify.
type witnessed struct {
	st *keyState
	m  *Manifest
}

func (r *Receipt) open() (*witnessed, error) {
	st, err := parseKEL(r.KEL)
	if err != nil {
		return nil, err
	}
	m, err := parseManifest(r.Manifest)
	if err != nil {
		return nil, err
	}
	if st.ID != r.Site || m.ID != st.ID || m.Key != st.SiteKey {
		return nil, errors.New("receipt does not hold a consistent key log and manifest for its site")
	}
	return &witnessed{st, m}, nil
}

// newer reports whether w is further along than other: a later key log
// event, or the same event and a later manifest.
func (w *witnessed) newer(other *witnessed) bool {
	return other == nil || w.st.Seq > other.st.Seq ||
		w.st.Seq == other.st.Seq && w.m.Seq > other.m.Seq
}

// fetchReceipts gathers the receipts a site's witnesses publish for it. It
// returns the newest that verifies and how many witnesses answered.
func fetchReceipts(id string, witnesses []Edge) (*witnessed, int) {
	var newest *witnessed
	answered := 0
	for _, w := range witnesses {
		wr, err := fetchSite(w.URL)
		if err != nil || wr.m.ID != w.ID {
			continue
		}
		data, err := get(wr.base + receiptDir + id + ".json")
		if err != nil {
			continue
		}
		var r Receipt
		if verify(data, wr.st.SiteKey, &r) != nil || r.Site != id || r.Witness != w.ID {
			continue
		}
		got, err := r.open()
		if err != nil {
			continue
		}
		answered++
		if got.newer(newest) {
			newest = got
		}
	}
	return newest, answered
}

// checkWitnessed refuses a key log or manifest that is older than, or
// forked from, what a site's witnesses have receipted. Manifests are only
// compared under the same log event: one signed by an earlier key, perhaps
// a stolen one, says nothing about what the current key may publish.
func checkWitnessed(w *witnessed, st *keyState, m *Manifest) error {
	if w == nil {
		return nil
	}
	if err := checkLog(w.st.Seq, w.st.Digests[w.st.Seq], st, "its witnesses have"); err != nil {
		return err
	}
	if st.Seq == w.st.Seq && m.Seq < w.m.Seq {
		return fmt.Errorf("its manifest is older than one its witnesses have seen (%d, they have seen %d); stale or rolled back", m.Seq, w.m.Seq)
	}
	return nil
}

func (s *Site) loadReceipt(id string) (*Receipt, error) {
	b, err := os.ReadFile(s.path("witness", id+".json"))
	if err != nil {
		return nil, err
	}
	var r Receipt
	return &r, json.Unmarshal(b, &r)
}

func (s *Site) saveReceipt(r *Receipt) error {
	if err := os.MkdirAll(s.path("witness"), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path("witness", r.Site+".json"), append(b, '\n'), 0o644)
}

// publishReceipts signs the stored receipts with the current site key, so
// they stay verifiable after this site rotates its own key.
func (s *Site) publishReceipts(key ed25519.PrivateKey, pub string) error {
	files, err := filepath.Glob(s.path("witness", "*.json"))
	if err != nil || len(files) == 0 {
		return err
	}
	if err := os.MkdirAll(filepath.Join(pub, receiptDir), 0o755); err != nil {
		return err
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		var r Receipt
		if err := json.Unmarshal(b, &r); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		data, err := sign(key, r)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(pub, receiptDir, filepath.Base(f)), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// witness polls each site this one has agreed to witness, at every address
// it last listed, and updates the receipt when it finds a newer key log or
// manifest. Polling every listed address is what lets a witness follow a
// move: a mirror that survives carries the new address list. It reports
// whether any receipt changed.
func (s *Site) witness() (bool, error) {
	now := time.Now().UTC().Truncate(time.Second)
	changed := false
	for i, w := range s.Witnessing {
		var last *witnessed
		addrs := []string{w.URL}
		old, err := s.loadReceipt(w.ID)
		if err == nil {
			if last, err = old.open(); err != nil {
				return changed, fmt.Errorf("receipt for %s: %w", w.Name, err)
			}
			addrs = append(addrs, last.m.addresses()...)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return changed, err
		}
		best := last
		var bestRemote *remote
		for _, a := range addresses(addrs[0], addrs[1:]) {
			r, err := fetchSite(a)
			if err != nil || r.m.ID != w.ID {
				continue
			}
			if last != nil {
				if err := checkLog(last.st.Seq, last.st.Digests[last.st.Seq], r.st, "you have"); err != nil {
					fmt.Printf("  %s at %s: %v; receipt kept\n", w.Name, a, err)
					continue
				}
			}
			if got := (&witnessed{r.st, r.m}); got.newer(best) {
				best, bestRemote = got, r
			}
		}
		if bestRemote == nil {
			continue
		}
		r := &Receipt{Site: w.ID, Witness: s.ID, Date: now, KEL: bestRemote.kel, Manifest: bestRemote.manifest}
		if err := s.saveReceipt(r); err != nil {
			return changed, err
		}
		s.Witnessing[i].Name, s.Witnessing[i].URL = best.m.Name, best.m.URL
		fmt.Printf("%s: witnessed %s at key log event %d, manifest %d, addresses %v\n",
			s.Name, best.m.Name, best.st.Seq, best.m.Seq, best.m.addresses())
		changed = true
	}
	if changed {
		return true, s.save()
	}
	return false, nil
}
