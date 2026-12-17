package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

const kelPath = "/.well-known/merrymakers-kel.json"

// Event is one entry in a site's key event log. The log is the site's
// identity: the ID is the digest of the inception event, and every later
// event chains to the one before it. Each event commits to the digest of the
// next rotation key without revealing that key, so whoever steals the
// current site key still cannot rotate the owner out. Witnesses names the
// sites that receipt this log; only a rotation can change them.
type Event struct {
	Seq       int       `json:"seq"`
	Type      string    `json:"type"`
	Prev      string    `json:"prev,omitempty"`
	Rotator   string    `json:"rotator,omitempty"`
	SiteKey   string    `json:"site_key"`
	Next      string    `json:"next"`
	Witnesses []Edge    `json:"witnesses,omitempty"`
	Date      time.Time `json:"date"`
}

// keyState is what replaying a log establishes.
type keyState struct {
	ID        string
	SiteKey   string
	Next      string
	Seq       int
	Digests   []string // digest of each event's payload, by seq
	Witnesses []Edge
}

func digest(b []byte) string {
	h := sha256.Sum256(b)
	return b64.EncodeToString(h[:])
}

func keyDigest(pub string) (string, error) {
	b, err := b64.DecodeString(pub)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return "", errors.New("bad public key")
	}
	return digest(b), nil
}

// recoveryKey derives the recovery key for rotation n from the recovery
// seed, so one paper sheet covers every rotation. A rotation reveals only
// a signature and the public half of key n; HKDF keeps the seed and the
// later keys out of reach.
func recoveryKey(seed []byte, n int) (ed25519.PrivateKey, error) {
	k, err := hkdf.Key(sha256.New, seed, nil, fmt.Sprintf("merrymakers recovery %d", n), ed25519.SeedSize)
	if err != nil {
		return nil, err
	}
	return ed25519.NewKeyFromSeed(k), nil
}

func publicKey(priv ed25519.PrivateKey) string {
	return b64.EncodeToString(priv.Public().(ed25519.PublicKey))
}

func replay(events []json.RawMessage) (*keyState, error) {
	var st *keyState
	for i, raw := range events {
		var env envelope
		var ev Event
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, fmt.Errorf("event %d: %w", i, err)
		}
		if err := json.Unmarshal(env.Payload, &ev); err != nil {
			return nil, fmt.Errorf("event %d: %w", i, err)
		}
		if ev.Seq != i {
			return nil, fmt.Errorf("event %d: out of sequence", i)
		}
		signer := ev.SiteKey
		if i == 0 {
			if ev.Type != "inception" {
				return nil, errors.New("log does not start with an inception event")
			}
		} else {
			if ev.Type != "rotation" {
				return nil, fmt.Errorf("event %d: unknown type %q", i, ev.Type)
			}
			if ev.Prev != st.Digests[i-1] {
				return nil, fmt.Errorf("event %d: does not chain to event %d", i, i-1)
			}
			if d, err := keyDigest(ev.Rotator); err != nil || d != st.Next {
				return nil, fmt.Errorf("event %d: rotation key was not committed in advance", i)
			}
			signer = ev.Rotator
		}
		if err := verify(raw, signer, &ev); err != nil {
			return nil, fmt.Errorf("event %d: %w", i, err)
		}
		d := digest(env.Payload)
		if i == 0 {
			st = &keyState{ID: d}
		}
		st.SiteKey, st.Next, st.Seq, st.Witnesses = ev.SiteKey, ev.Next, i, ev.Witnesses
		st.Digests = append(st.Digests, d)
	}
	if st == nil {
		return nil, errors.New("empty key log")
	}
	return st, nil
}

// checkHistory refuses a log that is behind, or has forked from, the last
// one this site saw for the same identity. That is what stops someone with
// a stolen, since-rotated key from replaying the old log.
func checkHistory(seen *Entry, st *keyState) error {
	if seen == nil {
		return nil
	}
	return checkLog(seen.Seq, seen.Last, st, "you have")
}

// checkLog refuses a log that is behind, or has forked from, event seq
// with digest last, as seen by who.
func checkLog(seq int, last string, st *keyState, who string) error {
	if st.Seq < seq {
		return fmt.Errorf("its key log is behind what %s already seen (event %d, %s seen %d); stale or forged", who, st.Seq, who, seq)
	}
	if st.Digests[seq] != last {
		return fmt.Errorf("its key log has forked from what %s already seen", who)
	}
	return nil
}

func (s *Site) loadKEL() ([]json.RawMessage, error) {
	b, err := os.ReadFile(s.path("kel.json"))
	if err != nil {
		return nil, err
	}
	var events []json.RawMessage
	return events, json.Unmarshal(b, &events)
}

func writeKEL(path string, events []json.RawMessage) error {
	b := []byte("[\n")
	for i, e := range events {
		if i > 0 {
			b = append(b, ",\n"...)
		}
		b = append(b, bytes.TrimSpace(e)...)
	}
	b = append(b, "\n]\n"...)
	return os.WriteFile(path, b, 0o644)
}

// incept creates the site key, the recovery seed, and the inception event
// whose digest becomes the site's permanent ID.
func (s *Site) incept(witnesses []Edge) error {
	sitePub, sitePriv, err := genKey()
	if err != nil {
		return err
	}
	seed, err := newSeed()
	if err != nil {
		return err
	}
	rec, err := recoveryKey(seed, 0)
	if err != nil {
		return err
	}
	next, err := keyDigest(publicKey(rec))
	if err != nil {
		return err
	}
	ev := Event{Seq: 0, Type: "inception", SiteKey: sitePub, Next: next, Witnesses: witnesses, Date: time.Now().UTC().Truncate(time.Second)}
	data, err := sign(sitePriv, ev)
	if err != nil {
		return err
	}
	events := []json.RawMessage{data}
	st, err := replay(events)
	if err != nil {
		return err
	}
	if err := writeKey(s.path("keys", "site.key"), sitePriv); err != nil {
		return err
	}
	if err := writeSeed(s.path("keys", "recovery.key"), seed); err != nil {
		return err
	}
	if err := writeKEL(s.path("kel.json"), events); err != nil {
		return err
	}
	s.ID, s.Key = st.ID, sitePub
	return s.save()
}

// rotate replaces the site key using the pre-committed recovery key and
// commits to the next key from the same recovery seed, so the owner's
// sheet stays valid. With reseed, it commits to a fresh seed instead, for
// when the old sheet may have been seen. Witnesses replaces the witness
// list; nil keeps the current one. The ID does not change.
func (s *Site) rotate(reseed bool, witnesses []Edge) error {
	events, err := s.loadKEL()
	if err != nil {
		return err
	}
	st, err := replay(events)
	if err != nil {
		return err
	}
	seed, err := loadSeed(s.path("keys", "recovery.key"))
	if err != nil {
		return err
	}
	rec, err := recoveryKey(seed, st.Seq)
	if err != nil {
		return err
	}
	recPub := publicKey(rec)
	if d, _ := keyDigest(recPub); d != st.Next {
		return errors.New("recovery.key is not the key this log committed to")
	}
	sitePub, sitePriv, err := genKey()
	if err != nil {
		return err
	}
	if reseed {
		if seed, err = newSeed(); err != nil {
			return err
		}
	}
	nextRec, err := recoveryKey(seed, st.Seq+1)
	if err != nil {
		return err
	}
	next, err := keyDigest(publicKey(nextRec))
	if err != nil {
		return err
	}
	if witnesses == nil {
		witnesses = st.Witnesses
	}
	ev := Event{
		Seq: st.Seq + 1, Type: "rotation", Prev: st.Digests[st.Seq],
		Rotator: recPub, SiteKey: sitePub, Next: next, Witnesses: witnesses,
		Date: time.Now().UTC().Truncate(time.Second),
	}
	data, err := sign(rec, ev)
	if err != nil {
		return err
	}
	events = append(events, data)
	if _, err := replay(events); err != nil {
		return err
	}
	if err := writeKEL(s.path("kel.json"), events); err != nil {
		return err
	}
	if err := writeKey(s.path("keys", "site.key"), sitePriv); err != nil {
		return err
	}
	if reseed {
		if err := writeSeed(s.path("keys", "recovery.key"), seed); err != nil {
			return err
		}
	}
	s.Key = sitePub
	return s.save()
}
