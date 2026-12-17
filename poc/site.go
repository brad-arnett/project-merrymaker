package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const manifestPath = "/.well-known/merrymakers.json"

var b64 = base64.RawURLEncoding

// Member is a person allowed to publish on a site, identified by their key.
type Member struct {
	Name string `json:"name"`
	Key  string `json:"key"`
}

// Edge is a site's statement about another site. The ID is the identity;
// the URL is only a hint for where to find it today.
type Edge struct {
	Name string `json:"name"`
	ID   string `json:"id"`
	URL  string `json:"url"`
}

func (e Edge) matches(s string) bool {
	return strings.EqualFold(e.Name, s) || (len(s) >= 6 && strings.HasPrefix(e.ID, s))
}

// Config is the owner's site.json. Private keys live beside it in keys/.
// ID is permanent; Key is the current site key, which rotation replaces.
// ManifestSeq counts published manifests. Mirrors are addresses besides
// URL that serve the same files, and Witnessing lists the sites this one
// has agreed to witness.
type Config struct {
	Name        string   `json:"name"`
	URL         string   `json:"url"`
	Mirrors     []string `json:"mirrors,omitempty"`
	ID          string   `json:"id"`
	Key         string   `json:"key"`
	ManifestSeq int      `json:"manifest_seq"`
	Members     []Member `json:"members"`
	Follows     []Edge   `json:"follows"`
	Witnessing  []Edge   `json:"witnessing,omitempty"`
}

// Manifest is what a site publishes at manifestPath, signed by its site key.
// Membership and follows live here so anyone can verify who speaks for the
// site and whom it vouches for. Seq rises with every manifest the site
// publishes, so a host can't pass off an older one as current.
type Manifest struct {
	V       int       `json:"v"`
	Seq     int       `json:"seq"`
	Name    string    `json:"name"`
	URL     string    `json:"url"`
	Mirrors []string  `json:"mirrors,omitempty"`
	ID      string    `json:"id"`
	Key     string    `json:"key"`
	Members []Member  `json:"members"`
	Follows []Edge    `json:"follows"`
	Feed    string    `json:"feed"`
	Updated time.Time `json:"updated"`
}

// addresses lists every address the manifest says the site is served at,
// main address first.
func (m *Manifest) addresses() []string {
	return addresses(m.URL, m.Mirrors)
}

func (c *Config) addresses() []string {
	return addresses(c.URL, c.Mirrors)
}

func addresses(main string, mirrors []string) []string {
	var out []string
	for _, a := range append([]string{main}, mirrors...) {
		if u, err := originURL(a); err == nil && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

type Post struct {
	Slug      string    `json:"slug"`
	Title     string    `json:"title"`
	Author    string    `json:"author"`
	AuthorKey string    `json:"author_key"`
	Date      time.Time `json:"date"`
	Body      string    `json:"body"`
}

type Site struct {
	Dir string
	Config
}

func loadSite(dir string) (*Site, error) {
	b, err := os.ReadFile(filepath.Join(dir, "site.json"))
	if err != nil {
		return nil, err
	}
	s := &Site{Dir: dir}
	if err := json.Unmarshal(b, &s.Config); err != nil {
		return nil, fmt.Errorf("site.json: %w", err)
	}
	return s, nil
}

func (s *Site) save() error {
	b, err := json.MarshalIndent(s.Config, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path("site.json"), append(b, '\n'), 0o644)
}

func (s *Site) path(p ...string) string {
	return filepath.Join(append([]string{s.Dir}, p...)...)
}

func (s *Site) member(name string) (Member, bool) {
	for _, m := range s.Members {
		if m.Name == name {
			return m, true
		}
	}
	return Member{}, false
}

func (s *Site) addMember(name string) error {
	if name == "" || strings.ContainsAny(name, `/\.`) {
		return fmt.Errorf("bad member name %q", name)
	}
	if _, ok := s.member(name); ok {
		return fmt.Errorf("%s already has a member named %s", s.Name, name)
	}
	key, err := newKey(s.path("keys", "members", name+".key"))
	if err != nil {
		return err
	}
	s.Members = append(s.Members, Member{Name: name, Key: key})
	fmt.Printf("%s: member %s, key %s\n", s.Name, name, short(key))
	return s.save()
}

func (s *Site) siteKey() (ed25519.PrivateKey, error) {
	return loadKey(s.path("keys", "site.key"))
}

func (s *Site) memberKey(name string) (ed25519.PrivateKey, error) {
	return loadKey(s.path("keys", "members", name+".key"))
}

func genKey() (string, ed25519.PrivateKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", nil, err
	}
	return b64.EncodeToString(pub), priv, nil
}

func writeKey(path string, priv ed25519.PrivateKey) error {
	return writeSeed(path, priv.Seed())
}

func writeSeed(path string, seed []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b64.EncodeToString(seed)+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func newSeed() ([]byte, error) {
	seed := make([]byte, ed25519.SeedSize)
	_, err := rand.Read(seed)
	return seed, err
}

// newKey writes a fresh private key to path and returns the public half.
func newKey(path string) (string, error) {
	if _, err := os.Stat(path); err == nil {
		return "", fmt.Errorf("%s already exists", path)
	}
	pub, priv, err := genKey()
	if err != nil {
		return "", err
	}
	return pub, writeKey(path, priv)
}

func loadKey(path string) (ed25519.PrivateKey, error) {
	seed, err := loadSeed(path)
	if err != nil {
		return nil, err
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

func loadSeed(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	seed, err := b64.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("%s: bad key", path)
	}
	return seed, nil
}

// Signed documents are an envelope around the exact payload bytes that were
// signed, so a verifier never has to re-serialize anything.
type envelope struct {
	Sig     string          `json:"sig"`
	Payload json.RawMessage `json:"payload"`
}

func sign(key ed25519.PrivateKey, v any) ([]byte, error) {
	payload, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	sig := b64.EncodeToString(ed25519.Sign(key, payload))
	return fmt.Appendf(nil, "{\"sig\": %q,\n\"payload\": %s\n}\n", sig, payload), nil
}

// verify checks that data was signed by pubkey and decodes its payload into v.
func verify(data []byte, pubkey string, v any) error {
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return err
	}
	pub, err := b64.DecodeString(pubkey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("bad public key")
	}
	sig, err := b64.DecodeString(env.Sig)
	if err != nil || !ed25519.Verify(pub, env.Payload, sig) {
		return errors.New("bad signature")
	}
	return json.Unmarshal(env.Payload, v)
}

// parseManifest verifies a manifest against the key it names. A valid
// signature proves the manifest is self-consistent, not that it deserves
// trust; trust comes from who vouches for the key.
func parseManifest(data []byte) (*Manifest, error) {
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(env.Payload, &m); err != nil {
		return nil, err
	}
	if err := verify(data, m.Key, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// allowPrivate lets fetches reach loopback and private addresses. It is
// set only when the crawling site itself lives on one, as in the demo.
var allowPrivate bool

var client = &http.Client{
	Timeout: 5 * time.Second,
	Transport: &http.Transport{
		DialContext: (&net.Dialer{Timeout: 5 * time.Second, Control: refusePrivate}).DialContext,
	},
}

// refusePrivate stops a manifest's follow list from steering crawlers at
// the owner's own machine or network. It checks the address actually
// dialed, after DNS, so a public name that resolves to a private address
// is refused too.
func refusePrivate(network, address string, _ syscall.RawConn) error {
	if allowPrivate {
		return nil
	}
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if !publicAddr(ap.Addr()) {
		return fmt.Errorf("refusing to fetch from non-public address %s", ap.Addr())
	}
	return nil
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func publicAddr(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && !a.IsPrivate() && !cgnat.Contains(a)
}

// localSite reports whether a site lives on the owner's own machine or
// network, where its neighbors presumably do too.
func localSite(siteURL string) bool {
	u, err := url.Parse(siteURL)
	if err != nil {
		return false
	}
	if h := u.Hostname(); h == "localhost" {
		return true
	} else if a, err := netip.ParseAddr(h); err == nil {
		return !publicAddr(a)
	}
	return false
}

func get(u string) ([]byte, error) {
	resp, err := client.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", u, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

// remote is a site as fetched from one of its addresses: its verified
// manifest and key log, and the bytes they were verified from.
type remote struct {
	base     string
	m        *Manifest
	st       *keyState
	manifest []byte
	kel      []byte
}

// fetchSite fetches and verifies a site's manifest and key event log, and
// checks that they agree: the manifest must claim the identity the log
// establishes and be signed by the key the log says is current.
func fetchSite(addr string) (*remote, error) {
	base, err := originURL(addr)
	if err != nil {
		return nil, err
	}
	r := &remote{base: base}
	if r.manifest, err = get(base + manifestPath); err != nil {
		return nil, err
	}
	if r.m, err = parseManifest(r.manifest); err != nil {
		return nil, fmt.Errorf("%s: %w", base, err)
	}
	// A manifest only speaks for the addresses it lists, so nobody can
	// republish someone else's manifest to hijack their address.
	if !slices.Contains(r.m.addresses(), base) {
		return nil, fmt.Errorf("%s serves a manifest claiming %s", base, r.m.URL)
	}
	if r.kel, err = get(base + kelPath); err != nil {
		return nil, err
	}
	if r.st, err = parseKEL(r.kel); err != nil {
		return nil, fmt.Errorf("%s: key log: %w", base, err)
	}
	if r.m.ID != r.st.ID {
		return nil, fmt.Errorf("%s: manifest claims an identity its key log does not establish", base)
	}
	if r.m.Key != r.st.SiteKey {
		return nil, fmt.Errorf("%s: manifest is signed by a key its log does not name as current", base)
	}
	return r, nil
}

func parseKEL(data []byte) (*keyState, error) {
	var events []json.RawMessage
	if err := json.Unmarshal(data, &events); err != nil {
		return nil, err
	}
	return replay(events)
}

// originURL reduces an address to the bare origin a site lives at. A site
// owns a whole origin; on a host shared by path, one tenant could otherwise
// claim another's address.
func originURL(s string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil {
		return "", err
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" {
		return "", fmt.Errorf("%q is not a site address; use scheme://host[:port] with no path", s)
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

func short(key string) string {
	if len(key) > 8 {
		return key[:8]
	}
	return key
}

func slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}
