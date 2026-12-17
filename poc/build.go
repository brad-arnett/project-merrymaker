package main

import (
	"crypto/ed25519"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const head = `<!doctype html>
<html lang="en"><head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<link rel="alternate" type="application/atom+xml" href="/feed.xml">
<style>
body{max-width:40rem;margin:2rem auto;padding:0 1rem;font:16px/1.55 system-ui,sans-serif}
.meta,footer{color:#666;font-size:.85em}footer{margin-top:3rem}code{font-size:.85em}
</style>
</head><body>
<header><a href="/">{{.Site.Name}}</a></header>
`

const foot = `<footer>site id <code>{{.Site.ID}}</code> ·
<a href="/.well-known/merrymakers.json">manifest</a> · <a href="/.well-known/merrymakers-kel.json">key log</a> ·
<a href="/feed.xml">feed</a></footer>
</body></html>
`

var indexTmpl = template.Must(template.New("index").Parse(head + `
<h1>{{.Site.Name}}</h1>
<h2>Posts</h2>
<ul>{{range .Posts}}
<li><a href="/posts/{{.Slug}}.html">{{.Title}}</a> <span class="meta">{{.Date.Format "2006-01-02"}} by {{.Author}}</span></li>
{{else}}<li>Nothing yet.</li>{{end}}</ul>
<h2>Members</h2>
<ul>{{range .Site.Members}}<li>{{.Name}} <code>{{.Key}}</code></li>{{end}}</ul>
<h2>Affiliates</h2>
<ul>{{range .Site.Follows}}<li><a href="{{.URL}}">{{.Name}}</a> <code>{{.ID}}</code></li>
{{else}}<li>None yet.</li>{{end}}</ul>
` + foot))

var postTmpl = template.Must(template.New("post").Parse(head + `
<article>
<h1>{{.Post.Title}}</h1>
<p class="meta">{{.Post.Date.Format "2006-01-02 15:04 MST"}} by {{.Post.Author}} ·
<a href="/posts/{{.Post.Slug}}.json">signed</a> by <code>{{.Post.AuthorKey}}</code></p>
{{range .Paras}}<p>{{.}}</p>
{{end}}</article>
` + foot))

// build regenerates public/ from site.json and the signed posts.
func (s *Site) build() error {
	pub := s.path("public")
	if err := os.RemoveAll(pub); err != nil {
		return err
	}
	for _, d := range []string{".well-known", "posts"} {
		if err := os.MkdirAll(filepath.Join(pub, d), 0o755); err != nil {
			return err
		}
	}

	posts, raw, err := s.loadPosts()
	if err != nil {
		return err
	}
	for _, p := range posts {
		if err := os.WriteFile(filepath.Join(pub, "posts", p.Slug+".json"), raw[p.Slug], 0o644); err != nil {
			return err
		}
		data := map[string]any{"Title": p.Title + " · " + s.Name, "Site": s, "Post": p, "Paras": paragraphs(p.Body)}
		if err := render(postTmpl, filepath.Join(pub, "posts", p.Slug+".html"), data); err != nil {
			return err
		}
	}
	if err := render(indexTmpl, filepath.Join(pub, "index.html"), map[string]any{"Title": s.Name, "Site": s, "Posts": posts}); err != nil {
		return err
	}
	if err := s.writeFeed(filepath.Join(pub, "feed.xml"), posts); err != nil {
		return err
	}

	key, err := s.siteKey()
	if err != nil {
		return err
	}
	if b64.EncodeToString(key.Public().(ed25519.PublicKey)) != s.Key {
		return fmt.Errorf("keys/site.key does not match the site key in site.json")
	}
	kel, err := os.ReadFile(s.path("kel.json"))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(pub, kelPath), kel, 0o644); err != nil {
		return err
	}
	s.ManifestSeq++
	if err := s.save(); err != nil {
		return err
	}
	m := Manifest{
		V:       1,
		Seq:     s.ManifestSeq,
		Name:    s.Name,
		URL:     s.URL,
		Mirrors: s.Mirrors,
		ID:      s.ID,
		Key:     s.Key,
		Members: s.Members,
		Follows: s.Follows,
		Feed:    s.URL + "/feed.xml",
		Updated: time.Now().UTC().Truncate(time.Second),
	}
	if m.Members == nil {
		m.Members = []Member{}
	}
	if m.Follows == nil {
		m.Follows = []Edge{}
	}
	data, err := sign(key, m)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(pub, manifestPath), data, 0o644); err != nil {
		return err
	}
	return s.publishReceipts(key, pub)
}

// loadPosts returns verified posts, newest first, plus their signed bytes.
// A post whose author key is no longer a member is left out, which is how
// revoking a member takes their posts off the site.
func (s *Site) loadPosts() ([]Post, map[string][]byte, error) {
	files, err := filepath.Glob(s.path("posts", "*.json"))
	if err != nil {
		return nil, nil, err
	}
	members := map[string]bool{}
	for _, m := range s.Members {
		members[m.Key] = true
	}
	var posts []Post
	raw := map[string][]byte{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, nil, err
		}
		var env envelope
		var p Post
		if err := json.Unmarshal(data, &env); err == nil {
			err = json.Unmarshal(env.Payload, &p)
		}
		if err == nil {
			err = verify(data, p.AuthorKey, &p)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: skipping %s: %v\n", s.Name, filepath.Base(f), err)
			continue
		}
		if !members[p.AuthorKey] {
			fmt.Fprintf(os.Stderr, "%s: skipping %s: author key is not a current member\n", s.Name, filepath.Base(f))
			continue
		}
		posts = append(posts, p)
		raw[p.Slug] = data
	}
	sort.Slice(posts, func(i, j int) bool { return posts[i].Date.After(posts[j].Date) })
	return posts, raw, nil
}

func render(t *template.Template, path string, data any) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := t.Execute(f, data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func paragraphs(body string) []string {
	var out []string
	for _, p := range strings.Split(body, "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

type atomLink struct {
	Href string `xml:"href,attr"`
}

type atomEntry struct {
	Title   string   `xml:"title"`
	ID      string   `xml:"id"`
	Updated string   `xml:"updated"`
	Link    atomLink `xml:"link"`
	Author  string   `xml:"author>name"`
	Content string   `xml:"content"`
}

type atomFeed struct {
	XMLName xml.Name    `xml:"http://www.w3.org/2005/Atom feed"`
	Title   string      `xml:"title"`
	ID      string      `xml:"id"`
	Updated string      `xml:"updated"`
	Link    atomLink    `xml:"link"`
	Entries []atomEntry `xml:"entry"`
}

func (s *Site) writeFeed(path string, posts []Post) error {
	f := atomFeed{Title: s.Name, ID: s.URL + "/", Link: atomLink{s.URL + "/"}}
	f.Updated = time.Now().UTC().Format(time.RFC3339)
	if len(posts) > 0 {
		f.Updated = posts[0].Date.Format(time.RFC3339)
	}
	for _, p := range posts {
		u := s.URL + "/posts/" + p.Slug + ".html"
		f.Entries = append(f.Entries, atomEntry{
			Title: p.Title, ID: u, Updated: p.Date.Format(time.RFC3339),
			Link: atomLink{u}, Author: p.Author, Content: p.Body,
		})
	}
	b, err := xml.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append([]byte(xml.Header), b...), 0o644)
}
