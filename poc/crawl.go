package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
)

// Entry is one discovered site in a site's own directory. Sites are keyed
// by ID, so a site that changes address or rotates keys is still the same
// site. Seq and Last record how far into its key log this site has seen,
// and ManifestSeq the newest manifest it has seen under that log event.
// Witnesses is the list the site's log names; Unwitnessed means none of
// them answered when this site first checked.
type Entry struct {
	ID          string    `json:"id"`
	Key         string    `json:"key"`
	Seq         int       `json:"seq"`
	Last        string    `json:"last_event"`
	ManifestSeq int       `json:"manifest_seq"`
	Name        string    `json:"name"`
	URL         string    `json:"url"`
	Mirrors     []string  `json:"mirrors,omitempty"`
	Witnesses   []Edge    `json:"witnesses,omitempty"`
	Unwitnessed bool      `json:"unwitnessed,omitempty"`
	Members     []string  `json:"members"`
	Hops        int       `json:"hops"`
	VouchedBy   []string  `json:"vouched_by"`
	FirstSeen   time.Time `json:"first_seen"`
	LastSeen    time.Time `json:"last_seen"`
	PrevURLs    []string  `json:"prev_urls,omitempty"`
}

type Directory struct {
	Crawled time.Time `json:"crawled"`
	Entries []*Entry  `json:"entries"`
}

func (s *Site) loadDirectory() (*Directory, error) {
	b, err := os.ReadFile(s.path("directory.json"))
	if err != nil {
		return nil, err
	}
	var d Directory
	return &d, json.Unmarshal(b, &d)
}

func (d *Directory) byID(id string) *Entry {
	for _, e := range d.Entries {
		if e.ID == id {
			return e
		}
	}
	return nil
}

func (d *Directory) find(target string) (*Entry, error) {
	var hits []*Entry
	for _, e := range d.Entries {
		if (Edge{Name: e.Name, ID: e.ID}).matches(target) {
			hits = append(hits, e)
		}
	}
	switch len(hits) {
	case 0:
		return nil, fmt.Errorf("%q is not in the directory", target)
	case 1:
		return hits[0], nil
	}
	return nil, fmt.Errorf("%q matches %d sites; use more of the id", target, len(hits))
}

// checkManifest refuses a manifest older than one already seen, which is
// how a host or mirror would undo an unfollow or bring back a removed
// member. Manifests are only compared under the same key log event: one
// signed before a rotation, perhaps with a stolen key, says nothing about
// what the new key may publish.
func checkManifest(seen *Entry, st *keyState, m *Manifest) error {
	if seen != nil && st.Seq == seen.Seq && m.Seq < seen.ManifestSeq {
		return fmt.Errorf("its manifest is older than one you have already seen (%d, you have seen %d); stale or rolled back", m.Seq, seen.ManifestSeq)
	}
	return nil
}

// Limits on how much work one crawl does, so that a manifest listing
// thousands of follows can't turn every crawler into a flood of requests.
const (
	maxEdges   = 256  // follows crawled per manifest
	maxFetches = 1000 // distinct addresses fetched per crawl
)

// crawl walks follow edges outward from this site's own follows, verifying
// each manifest and key log, and records what it finds in directory.json.
// Sites met for the first time are checked against their witnesses, and a
// site that can't be found where an edge said is looked up through its
// witnesses. Then it polls the sites this one witnesses. It only reads
// public files from servers; no reader or peer addresses are involved.
func (s *Site) crawl(maxHops int) error {
	allowPrivate = localSite(s.URL)
	prev := map[string]*Entry{}
	if old, err := s.loadDirectory(); err == nil {
		for _, e := range old.Entries {
			prev[e.ID] = e
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	found := map[string]*Entry{}
	known := func(id string) *Entry {
		if e := found[id]; e != nil {
			return e
		}
		return prev[id]
	}
	vouches := map[string]map[string]bool{}
	vouch := func(target, by string) {
		if vouches[target] == nil {
			vouches[target] = map[string]bool{}
		}
		vouches[target][by] = true
	}

	type item struct {
		url, wantID string
		hops        int
	}
	var queue []item
	enqueue := func(addr, id string, hops int) {
		// Edges name an origin; anything else, such as a path or query
		// string that would make one site look like many, is dropped.
		if u, err := originURL(addr); err == nil {
			queue = append(queue, item{u, id, hops})
		}
	}
	for _, e := range s.Follows {
		enqueue(e.URL, e.ID, 1)
		vouch(e.ID, s.Name+" (you)")
	}

	// What each site's witnesses report, asked at most once per crawl.
	type report struct {
		w        *witnessed
		answered int
	}
	reports := map[string]*report{}
	witnessesSay := func(id string, witnesses []Edge) *report {
		if r := reports[id]; r != nil {
			return r
		}
		r := &report{}
		r.w, r.answered = fetchReceipts(id, witnesses)
		reports[id] = r
		return r
	}
	// lost asks a site's witnesses where it went, when the address an edge
	// gave for it fails or now belongs to someone else.
	located := map[string]bool{}
	lost := func(it item) {
		e := known(it.wantID)
		if e == nil || found[it.wantID] != nil || located[it.wantID] {
			return
		}
		located[it.wantID] = true
		r := witnessesSay(it.wantID, e.Witnesses)
		if r.w == nil {
			return
		}
		fmt.Printf("  asked %s's witnesses where it went: %s\n", e.Name, strings.Join(r.w.m.addresses(), ", "))
		for _, a := range r.w.m.addresses() {
			enqueue(a, it.wantID, it.hops)
		}
	}

	type result struct {
		r   *remote
		err error
	}
	fetched := map[string]*result{}
	seen := map[string]bool{} // address and the ID wanted there
	capped := false
	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		k := it.url + " " + it.wantID
		if seen[k] {
			continue
		}
		seen[k] = true
		res := fetched[it.url]
		if res == nil {
			if len(fetched) == maxFetches {
				capped = true
				continue
			}
			res = &result{}
			res.r, res.err = fetchSite(it.url)
			fetched[it.url] = res
			if res.err != nil {
				fmt.Printf("  unreachable or invalid: %v\n", res.err)
			}
		}
		if res.err != nil {
			lost(it)
			continue
		}
		m, st := res.r.m, res.r.st
		if m.ID != it.wantID {
			// The address now belongs to some other identity. The edge
			// was a hint, so the newcomer inherits nothing from it: not
			// the vouch, the hop distance, or a crawl of its own edges.
			fmt.Printf("  %s is now %s (id %s), not the site that was vouched for; skipped\n", it.url, m.Name, short(m.ID))
			lost(it)
			continue
		}
		if m.ID == s.ID {
			continue
		}
		before := known(m.ID)
		unwitnessed := before != nil && before.Unwitnessed
		if before == nil || unwitnessed {
			// Nothing of our own to compare against, so compare against
			// what the site's witnesses have receipted.
			r := witnessesSay(m.ID, st.Witnesses)
			if err := checkWitnessed(r.w, st, m); err != nil {
				fmt.Printf("  rejected %s at %s: %v\n", m.Name, it.url, err)
				continue
			}
			unwitnessed = r.answered == 0
		}
		if err := checkHistory(before, st); err != nil {
			fmt.Printf("  rejected %s at %s: %v\n", m.Name, it.url, err)
			continue
		}
		if err := checkManifest(before, st, m); err != nil {
			fmt.Printf("  rejected %s at %s: %v\n", m.Name, it.url, err)
			continue
		}
		if e := found[m.ID]; e != nil && (st.Seq < e.Seq || st.Seq == e.Seq && m.Seq <= e.ManifestSeq) {
			continue
		}
		if p := prev[m.ID]; p != nil && st.Seq > p.Seq {
			fmt.Printf("  %s rotated keys (log event %d); same identity\n", m.Name, st.Seq)
		}
		e := found[m.ID]
		if e == nil {
			e = &Entry{ID: m.ID, Hops: it.hops, FirstSeen: now}
			if p := prev[m.ID]; p != nil {
				e.FirstSeen, e.PrevURLs = p.FirstSeen, p.PrevURLs
				if p.URL != m.URL {
					e.PrevURLs = append(e.PrevURLs, p.URL)
				}
			}
			found[m.ID] = e
		}
		e.Name, e.URL, e.Mirrors, e.LastSeen = m.Name, m.URL, m.Mirrors, now
		e.Key, e.Seq, e.Last, e.ManifestSeq = st.SiteKey, st.Seq, st.Digests[st.Seq], m.Seq
		e.Witnesses, e.Unwitnessed = st.Witnesses, unwitnessed
		e.Members = e.Members[:0]
		for _, mem := range m.Members {
			e.Members = append(e.Members, mem.Name)
		}
		for i, f := range m.Follows {
			if i == maxEdges {
				fmt.Printf("  %s lists %d follows; crawling only the first %d\n", m.Name, len(m.Follows), maxEdges)
				break
			}
			vouch(f.ID, m.Name)
			if it.hops < maxHops {
				enqueue(f.URL, f.ID, it.hops+1)
			}
		}
	}
	if capped {
		fmt.Printf("  stopped after fetching %d addresses\n", maxFetches)
	}

	// Sites this crawl didn't reach, or refused, keep their entries, so
	// what this site has seen of their logs and manifests still guards
	// the next crawl.
	entries := maps.Clone(found)
	for id, p := range prev {
		if entries[id] == nil {
			entries[id] = p
		}
	}

	d := &Directory{Crawled: now}
	for _, e := range entries {
		e.VouchedBy = e.VouchedBy[:0]
		for by := range vouches[e.ID] {
			e.VouchedBy = append(e.VouchedBy, by)
		}
		sort.Strings(e.VouchedBy)
		d.Entries = append(d.Entries, e)
	}
	following := s.followingIDs()
	sort.Slice(d.Entries, func(i, j int) bool {
		a, b := d.Entries[i], d.Entries[j]
		if following[a.ID] != following[b.ID] {
			return following[a.ID]
		}
		if a.Hops != b.Hops {
			return a.Hops < b.Hops
		}
		if len(a.VouchedBy) != len(b.VouchedBy) {
			return len(a.VouchedBy) > len(b.VouchedBy)
		}
		return a.Name < b.Name
	})
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.path("directory.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	if len(s.Follows) > 0 {
		fmt.Printf("%s: crawled %d sites within %d hops\n", s.Name, len(found), maxHops)
	}

	// If a followed site turned up at a new address, keep following it
	// there. Same ID, same site: the relationship survives the move. But
	// anyone can advertise an address for a site, so the follow moves only
	// when one of the site's witnesses has seen that address in the site's
	// own manifest.
	moved := false
	for i, f := range s.Follows {
		e := found[f.ID]
		if e == nil || slices.Contains(addresses(e.URL, e.Mirrors), f.URL) {
			continue
		}
		r := witnessesSay(e.ID, e.Witnesses)
		if r.w == nil || !slices.Contains(r.w.m.addresses(), e.URL) {
			fmt.Printf("%s: %s turned up at %s, but no witness confirms that address; follow left at %s\n", s.Name, e.Name, e.URL, f.URL)
			continue
		}
		fmt.Printf("%s: %s moved from %s to %s, confirmed by its witnesses; follow updated\n", s.Name, e.Name, f.URL, e.URL)
		s.Follows[i].URL, s.Follows[i].Name = e.URL, e.Name
		moved = true
	}
	if moved {
		if err := s.save(); err != nil {
			return err
		}
	}
	receipted, err := s.witness()
	if err != nil {
		return err
	}
	if moved || receipted {
		return s.build()
	}
	return nil
}

func (s *Site) followingIDs() map[string]bool {
	ids := map[string]bool{}
	for _, f := range s.Follows {
		ids[f.ID] = true
	}
	return ids
}

func (s *Site) printDirectory(d *Directory) {
	following := s.followingIDs()
	fmt.Printf("%s's directory (crawled %s)\n", s.Name, d.Crawled.Local().Format("15:04:05"))
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "\tNAME\tURL\tHOPS\tMEMBERS\tVOUCHED BY\tWITNESSES\tID\tROTATIONS")
	for _, e := range d.Entries {
		mark := " "
		if following[e.ID] {
			mark = "*"
		}
		u := e.URL
		if len(e.PrevURLs) > 0 {
			u += " (was " + strings.Join(e.PrevURLs, ", ") + ")"
		}
		wit := fmt.Sprint(len(e.Witnesses))
		if e.Unwitnessed {
			wit = "unwitnessed"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\t%s\t%s\t%s\t%d\n", mark, e.Name, u, e.Hops,
			strings.Join(e.Members, ","), strings.Join(e.VouchedBy, ", "), wit, short(e.ID), e.Seq)
	}
	w.Flush()
	fmt.Println("* = allowlisted (you follow it)")
}
