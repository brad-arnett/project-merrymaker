// mm is a local proof of concept for self-owned, key-identified sites that
// find each other by crawling signed manifests. Nothing here talks to any
// server the authors run; every site is its own authority.
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const usage = `mm: Merrymakers proof of concept

usage:
  mm init -name NAME -url URL [-member NAME] [-witnesses URL,...] DIR
  mm member DIR NAME              add a member (author) key to a site
  mm post [-author NAME] -title TITLE DIR < body.txt
  mm build DIR
  mm serve DIR [URL]              serve DIR/public at the site's URL or a mirror
  mm follow DIR URL|NAME|ID       allowlist a site (a signed edge)
  mm unfollow DIR NAME|ID
  mm seturl DIR URL               move the site to a new address
  mm mirror DIR URL               add an address that serves the same files
  mm rotate [-new-recovery] [-witnesses URL,...] DIR
                                  replace the site key using the recovery key
  mm witness DIR URL              agree to witness a site
  mm crawl [-hops N] DIR          discover sites, then poll witnessed sites
  mm directory DIR                list discovered sites
`

func main() {
	cmds := map[string]func([]string) error{
		"init":      cmdInit,
		"member":    cmdMember,
		"post":      cmdPost,
		"build":     cmdBuild,
		"serve":     cmdServe,
		"mirror":    cmdMirror,
		"witness":   cmdWitness,
		"follow":    cmdFollow,
		"unfollow":  cmdUnfollow,
		"seturl":    cmdSetURL,
		"rotate":    cmdRotate,
		"crawl":     cmdCrawl,
		"directory": cmdDirectory,
	}
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cmd, ok := cmds[os.Args[1]]
	if !ok {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := cmd(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "mm:", err)
		os.Exit(1)
	}
}

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	name := fs.String("name", "", "site name")
	siteURL := fs.String("url", "", "site URL, e.g. http://localhost:8081")
	member := fs.String("member", "owner", "first member's name")
	witnessList := fs.String("witnesses", "", "comma-separated addresses of the sites that will witness this one")
	fs.Parse(args)
	if fs.NArg() != 1 || *name == "" || *siteURL == "" {
		return fmt.Errorf("usage: mm init -name NAME -url URL [-member NAME] [-witnesses URL,...] DIR")
	}
	dir := fs.Arg(0)
	if _, err := os.Stat(filepath.Join(dir, "site.json")); err == nil {
		return fmt.Errorf("%s already has a site", dir)
	}
	u, err := originURL(*siteURL)
	if err != nil {
		return err
	}
	s := &Site{Dir: dir, Config: Config{Name: *name, URL: u}}
	witnesses, err := resolveWitnesses(s, *witnessList)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.path("posts"), 0o755); err != nil {
		return err
	}
	if err := s.incept(witnesses); err != nil {
		return err
	}
	fmt.Printf("%s: site id %s, site key %s\n", s.Name, short(s.ID), short(s.Key))
	if err := s.addMember(*member); err != nil {
		return err
	}
	return s.build()
}

// resolveWitnesses fetches each listed witness site to learn its ID. An
// empty list returns nil.
func resolveWitnesses(s *Site, list string) ([]Edge, error) {
	if list == "" {
		return nil, nil
	}
	allowPrivate = localSite(s.URL)
	var out []Edge
	for _, a := range strings.Split(list, ",") {
		r, err := fetchSite(a)
		if err != nil {
			return nil, fmt.Errorf("witness %s: %w", a, err)
		}
		out = append(out, Edge{Name: r.m.Name, ID: r.m.ID, URL: r.m.URL})
		fmt.Printf("%s: witness %s (id %s)\n", s.Name, r.m.Name, short(r.m.ID))
	}
	return out, nil
}

func cmdRotate(args []string) error {
	fs := flag.NewFlagSet("rotate", flag.ExitOnError)
	reseed := fs.Bool("new-recovery", false, "replace the recovery sheet too, if it may have been seen")
	witnessList := fs.String("witnesses", "", "replace the witness list with these comma-separated addresses")
	fs.Parse(args)
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: mm rotate [-new-recovery] [-witnesses URL,...] DIR")
	}
	s, err := loadSite(fs.Arg(0))
	if err != nil {
		return err
	}
	witnesses, err := resolveWitnesses(s, *witnessList)
	if err != nil {
		return err
	}
	old := s.Key
	if err := s.rotate(*reseed, witnesses); err != nil {
		return err
	}
	sheet := "same recovery sheet"
	if *reseed {
		sheet = "new recovery sheet written"
	}
	fmt.Printf("%s: rotated site key %s -> %s, same id %s; %s\n",
		s.Name, short(old), short(s.Key), short(s.ID), sheet)
	// Member keys are separate from the site key, and in this proof of
	// concept they sit on the same machine.
	fmt.Printf("%s: member keys are not rotated; if they were on the stolen machine too, those members' posts can still be forged\n", s.Name)
	return s.build()
}

func cmdMember(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: mm member DIR NAME")
	}
	s, err := loadSite(args[0])
	if err != nil {
		return err
	}
	if err := s.addMember(args[1]); err != nil {
		return err
	}
	return s.build()
}

func cmdPost(args []string) error {
	fs := flag.NewFlagSet("post", flag.ExitOnError)
	author := fs.String("author", "", "member name (default: the only member)")
	title := fs.String("title", "", "post title")
	fs.Parse(args)
	if fs.NArg() != 1 || *title == "" {
		return fmt.Errorf("usage: mm post [-author NAME] -title TITLE DIR < body.txt")
	}
	s, err := loadSite(fs.Arg(0))
	if err != nil {
		return err
	}
	if *author == "" && len(s.Members) == 1 {
		*author = s.Members[0].Name
	}
	m, ok := s.member(*author)
	if !ok {
		return fmt.Errorf("%q is not a member of %s", *author, s.Name)
	}
	key, err := s.memberKey(m.Name)
	if err != nil {
		return err
	}
	body, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Truncate(time.Second)
	p := Post{
		Slug:      now.Format("2006-01-02") + "-" + slugify(*title),
		Title:     *title,
		Author:    m.Name,
		AuthorKey: m.Key,
		Date:      now,
		Body:      strings.TrimSpace(string(body)),
	}
	// The author signs, not the site: posts stay attributable to a person
	// even when several people share one site.
	data, err := sign(key, p)
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.path("posts", p.Slug+".json"), data, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: posted %q as %s\n", s.Name, p.Title, m.Name)
	return s.build()
}

func cmdBuild(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: mm build DIR")
	}
	s, err := loadSite(args[0])
	if err != nil {
		return err
	}
	return s.build()
}

func cmdServe(args []string) error {
	if len(args) != 1 && len(args) != 2 {
		return fmt.Errorf("usage: mm serve DIR [URL]")
	}
	s, err := loadSite(args[0])
	if err != nil {
		return err
	}
	addr := s.URL
	if len(args) == 2 {
		if addr, err = originURL(args[1]); err != nil {
			return err
		}
		if !slices.Contains(s.addresses(), addr) {
			return fmt.Errorf("%s is not one of %s's addresses", addr, s.Name)
		}
	}
	u, err := url.Parse(addr)
	if err != nil {
		return err
	}
	fmt.Printf("serving %s at %s\n", s.Name, addr)
	return http.ListenAndServe(u.Host, http.FileServer(http.Dir(s.path("public"))))
}

func cmdMirror(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: mm mirror DIR URL")
	}
	s, err := loadSite(args[0])
	if err != nil {
		return err
	}
	u, err := originURL(args[1])
	if err != nil {
		return err
	}
	if slices.Contains(s.addresses(), u) {
		return fmt.Errorf("%s already lists %s", s.Name, u)
	}
	s.Mirrors = append(s.Mirrors, u)
	if err := s.save(); err != nil {
		return err
	}
	fmt.Printf("%s: mirrored at %s\n", s.Name, u)
	return s.build()
}

func cmdWitness(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: mm witness DIR URL")
	}
	s, err := loadSite(args[0])
	if err != nil {
		return err
	}
	allowPrivate = localSite(s.URL)
	r, err := fetchSite(args[1])
	if err != nil {
		return err
	}
	if slices.ContainsFunc(s.Witnessing, func(e Edge) bool { return e.ID == r.m.ID }) {
		return fmt.Errorf("%s already witnesses %s", s.Name, r.m.Name)
	}
	s.Witnessing = append(s.Witnessing, Edge{Name: r.m.Name, ID: r.m.ID, URL: r.m.URL})
	fmt.Printf("%s: agreed to witness %s (id %s); receipts follow on each crawl\n", s.Name, r.m.Name, short(r.m.ID))
	return s.save()
}

func cmdFollow(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: mm follow DIR URL|NAME|KEY")
	}
	s, err := loadSite(args[0])
	if err != nil {
		return err
	}
	target := args[1]
	var e Edge
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		allowPrivate = localSite(s.URL)
		r, err := fetchSite(target)
		if err != nil {
			return err
		}
		m, st := r.m, r.st
		var seen *Entry
		if d, err := s.loadDirectory(); err == nil {
			seen = d.byID(m.ID)
		}
		if err := checkHistory(seen, st); err != nil {
			return fmt.Errorf("refusing %s at %s: %v", m.Name, target, err)
		}
		if err := checkManifest(seen, st, m); err != nil {
			return fmt.Errorf("refusing %s at %s: %v", m.Name, target, err)
		}
		if seen == nil {
			// First contact: check against the site's witnesses instead.
			w, _ := fetchReceipts(m.ID, st.Witnesses)
			if err := checkWitnessed(w, st, m); err != nil {
				return fmt.Errorf("refusing %s at %s: %v", m.Name, target, err)
			}
		}
		e = Edge{Name: m.Name, ID: m.ID, URL: m.URL}
	} else {
		d, err := s.loadDirectory()
		if err != nil {
			return fmt.Errorf("no directory yet; run mm crawl or follow by URL")
		}
		entry, err := d.find(target)
		if err != nil {
			return err
		}
		e = Edge{Name: entry.Name, ID: entry.ID, URL: entry.URL}
	}
	if e.ID == s.ID {
		return fmt.Errorf("a site cannot follow itself")
	}
	replaced := false
	for i := range s.Follows {
		if s.Follows[i].ID == e.ID {
			s.Follows[i] = e
			replaced = true
		}
	}
	if !replaced {
		s.Follows = append(s.Follows, e)
	}
	if err := s.save(); err != nil {
		return err
	}
	fmt.Printf("%s: follows %s at %s (id %s)\n", s.Name, e.Name, e.URL, short(e.ID))
	return s.build()
}

func cmdUnfollow(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: mm unfollow DIR NAME|KEY")
	}
	s, err := loadSite(args[0])
	if err != nil {
		return err
	}
	kept := s.Follows[:0]
	for _, e := range s.Follows {
		if !e.matches(args[1]) {
			kept = append(kept, e)
		}
	}
	if len(kept) == len(s.Follows) {
		return fmt.Errorf("%s does not follow %q", s.Name, args[1])
	}
	s.Follows = kept
	if err := s.save(); err != nil {
		return err
	}
	return s.build()
}

func cmdSetURL(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: mm seturl DIR URL")
	}
	s, err := loadSite(args[0])
	if err != nil {
		return err
	}
	u, err := originURL(args[1])
	if err != nil {
		return err
	}
	old := s.URL
	s.URL = u
	s.Mirrors = slices.DeleteFunc(s.Mirrors, func(m string) bool { return m == u })
	if err := s.save(); err != nil {
		return err
	}
	fmt.Printf("%s: moved from %s to %s, same id %s\n", s.Name, old, s.URL, short(s.ID))
	return s.build()
}

func cmdCrawl(args []string) error {
	fs := flag.NewFlagSet("crawl", flag.ExitOnError)
	hops := fs.Int("hops", 3, "how many follow edges away to crawl")
	fs.Parse(args)
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: mm crawl [-hops N] DIR")
	}
	s, err := loadSite(fs.Arg(0))
	if err != nil {
		return err
	}
	return s.crawl(*hops)
}

func cmdDirectory(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: mm directory DIR")
	}
	s, err := loadSite(args[0])
	if err != nil {
		return err
	}
	d, err := s.loadDirectory()
	if err != nil {
		return fmt.Errorf("no directory yet; run mm crawl")
	}
	s.printDirectory(d)
	return nil
}
