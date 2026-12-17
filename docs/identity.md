# Identity, witnesses, and moving

This is the part that's built in the [proof of concept](../poc/README.md), and it's the part I most want someone to attack.

All keys are Ed25519: 32-byte seeds, 32-byte public keys, 64-byte signatures, base64url-encoded. Signatures prove who said something and that it wasn't changed. Nothing is encrypted, because everything published is public.

## Keys

```mermaid
flowchart TD
    R["Recovery key<br/>offline: paper sheet or hardware key<br/>used only to rotate"] --> S["Site key<br/>owner's computer, OS keychain<br/>signs the manifest"]
    S --> D["Device keys<br/>one per laptop or phone"]
    S --> M["Member grants<br/>each member's key stays on their own machine"]
```

Each layer can revoke the one below it. Losing a laptop costs you a device key. Only the recovery key can replace the site key.

No keys live on the server. The owner's machine does the signing and the host receives files that are already signed. The only secrets a host ever sees are upload credentials. You can revoke those at the provider, and they give no power over the site's identity. A compromised host can serve stale or missing files, but it can't forge anything that will verify.

### Storage and recovery

- Private keys go in the OS secret store: Keychain, Windows Credential Manager or DPAPI, or Secret Service. Hardware keys are optional.
- The wizard prints a recovery sheet with a QR code and a list of words, and tells the owner to treat it like the deed to their site and keep it with their passport. The recovery key is never written to disk.
- One sheet covers every rotation, because it holds a seed rather than a key. Rotation *n* is signed by the key HKDF derives from the seed for *n*, and it commits to the key for *n*+1. Using a key reveals a signature and a public key, which tell an attacker nothing about the seed. If the sheet might have been seen, `mm rotate -new-recovery` commits to a key from a fresh seed, so the old sheet can't sign anything after that rotation. That only helps if you rotate first. Whoever saw the sheet can sign a competing rotation at the same point in the log, and nothing decides which one wins ([open problems](open-problems.md#a-leaked-recovery-sheet-starts-a-race-nobody-can-settle)).
- Optionally, the recovery key can be split 3-of-5 among trusted people with Shamir's secret sharing.
- There's an encrypted export for backups.

If you lose both the recovery sheet and the site key, the identity is gone for good. If someone else gets the sheet, you're probably in the same place. There's no support line to call. That's the trade.

## Identity is a key event log

A site's identity isn't its current key. It's a signed, append-only key event log, borrowed from KERI and Bluesky's did:plc:

- The first event is called inception, and it names the initial site key. **The site's ID is the digest of the inception event**, and it never changes.
- Each later event chains to the previous one by digest and is signed by a key that's allowed to make it.
- Pre-rotation: every event commits to the digest of the next recovery key without revealing the key. A rotation only counts if it's signed by the key that was committed in advance, so stealing the current site key doesn't let anyone rotate the owner out.
- The log is published at `/.well-known/merrymakers-kel.json`. Anyone can replay it from inception to find the current key.

Recommendations, subscriptions, comments, labels, and blocks all point at IDs. That means a site can change address or rotate every key it has without losing its readers.

### Stale and forked logs

Each site keeps a planetary map, which is its record of what its crawls have found ([readers](readers.md#planetary-universe-multiverse)). For every other site, the map remembers how far into that site's log it has seen, by sequence number and digest. If a log is behind that point, or branches off from it, the crawler refuses it. That stops a thief from replaying the old log with a stolen key the owner has since rotated out. When a crawl can't reach a site, or refuses one, the site's entry stays in the map so the record is still there next time.

That only protects crawlers that have seen the site before. Someone meeting a site for the first time can be shown a stale log, and first contact is the common case. Witnesses exist to cover it.

## Witnesses

A witness is another site that says, in a signed receipt, "I've seen X's log up to event *n*." Anyone who finds a receipt for event 1 knows that a log ending at event 0 is stale.

In other systems witnesses are online services, like KERI's witness servers or Certificate Transparency's log operators. Merrymakers sites are static files and can't sign anything on request. So witnessing is something a site's `mm` does while it crawls, and receipts are just more static files.

- **Receipts.** When a witness's crawl finds a new log event or a newer manifest from a site it witnesses, it signs a receipt with its own site key. The receipt holds the site's ID, the date, and the site's key log and newest manifest exactly as the site signed them. It's published at `/.well-known/merrymakers-witness/<site-id>.json`, one file per site, and overwritten whenever the site changes. The witness re-signs its receipts every time it publishes, so they survive the witness rotating its own key.
- **Receipts carry the signed documents, not digests.** The first version used event numbers and digests. A dishonest witness could claim "event 99" and get every newcomer to refuse the real log as stale. I found that while building it. With the signed documents inside, a verifier replays the receipt's log and checks the manifest against it, so a witness can only report what the site actually signed. The PoC also checks the receipt against the witness's own key log, but that turns out to add nothing. The documents inside are what prove anything, so a witness's signature is ceremony ([open problems](open-problems.md#leftovers-from-things-that-are-mostly-solved)). A witness is really a copy of the site's key log kept at an address the log names.
- **Witnesses are named in the log.** The inception event names them by ID with address hints. Changing them takes a rotation, and rotations take the recovery sheet. So a thief can't put his own witnesses in, whether he's replaying an old log or holding the current site key.
- **They're checked at first contact.** A crawler meeting a site fetches receipts from the witnesses the site's log names and takes the highest event any of them has receipted. A log shorter than that is stale and gets refused. If the digests disagree at that event, the log has forked, and it's refused with a warning. Manifests are checked the same way: one older than the newest any witness has receipted under the same log event is refused. Crawlers that have history keep checking against it as well.

A receipt isn't an endorsement. It says a log reached a certain event and says nothing about what the site publishes. Witnesses fetch only manifests and key logs, never works or media, so they never handle content. A receipt carries no weight in trust or ranking.

**One honest witness is enough.** A receipt for event 1 proves event 0 is stale, and nothing published later undoes that. Colluding or sybil witnesses can't make a stale log look current. Because receipts carry what the site signed, they can't make a current log look stale either. The worst a bad witness can do is go quiet or report something old, so there's no voting threshold. The attack that's left is cutting a newcomer off from every honest witness, which is why a site should have several of them on different hosts and registrars.

Decisions:

- **Fail open.** If none of a site's witnesses answer, the crawler accepts the log on first contact and marks the site *unwitnessed* in its map, the way a browser flags a bad certificate. Failing closed would let anyone who takes down your witnesses make you unreachable to newcomers.
- **Receipts are evidence, not a requirement.** An event is valid without receipts. If receipts were required, a rotation after a theft wouldn't count until the witnesses polled, which can take hours. The cost of this choice is a window between a rotation and the next poll in which a newcomer can still accept the stale log.
- **Only the recovery sheet changes witnesses.** If the site key could change them, a thief holding it would put in his own.
- **Three to five witnesses, spread out.** The wizard suggests creators the owner already knows and lists public volunteers, including any the project runs. It preselects none of them.

What a witness signs up for: poll the sites it witnesses often (hourly or so), keep its receipts current, and keep its own site up. When a rotation drops a witness, it keeps its last receipt up for a while, since that receipt is how a newcomer with the old witness list finds out about the rotation. When a witness sees a log fork from what it receipted, it keeps its receipt and adds the conflicting digest as evidence. Planetary maps show when each witness last receipted, and the wizard nags owners whose witnesses have gone quiet.

Timestamping, with OpenTimestamps or anything like it, isn't a substitute. It proves an event existed by some date. It doesn't prove that no later event exists, and the later event is exactly what a stale log hides.

There's a known weak spot. Witnesses' address hints live in the key log, so when a witness moves, every site it witnesses has to do a recovery-sheet rotation to update the hint. Worse, a newcomer checking a stale log uses the hints *in that log*, and the thief chooses which log to serve. He'll use the oldest one he can, whose witnesses are the most likely to have moved. If none of them answer, the crawler fails open and accepts the log. So protection against an old stolen key gets weaker over time. See [open problems](open-problems.md#witness-address-hints-live-in-the-key-log).

## Manifests

Each site publishes `/.well-known/merrymakers.json`, signed by its current site key. It holds the ID, name, addresses, members and their handles, feeds, support links, and recommendations. A recommendation is a signed edge to another site. `mm` calls them follows.

- Signed documents wrap the exact payload bytes that were signed, so verifiers never have to re-serialize anything.
- A manifest only counts at an address it lists. You can't take over someone's address by republishing their manifest there.
- Addresses are bare origins (`https://host[:port]`, no path). A site owns a whole origin, so tenants on a host shared by path, like S3 path-style buckets or project pages, can't claim each other's addresses.
- Each manifest has a sequence number that goes up with every publish. Maps refuse any number lower than one they've already seen. That stops a host or mirror from serving an old manifest to bring back a removed member, a withdrawn recommendation, or an old tip link.
- Sequence numbers are only compared within the same key log event. Otherwise a thief with a stolen key could sign manifest 999 before the owner rotates, and crawlers that saw it would refuse the owner's real manifests forever. I found that one while building, too.
- Crawlers that have no history with a site check the sequence number against witness receipts instead.

## Addresses and moves

The manifest lists every address the site uses, and each one has a role:

- **main**: where the pages are served.
- **mirror**: another full copy. Optional.
- **beacon**: serves only the manifest and key log, a few kilobytes, so a move can still be found after every full copy is gone.
- **media**: a hostname of the owner's that serves `content/`, usually through a CDN ([publishing](publishing.md#media-hostnames-and-cdns)).

Crawlers and readers try the main address and the mirrors in turn, and they never load works from a beacon. Changing addresses only needs the site key. The key log is limited to key events, so moving never needs the recovery sheet.

A moved site has no way to announce that it moved. But its witnesses already poll it at every address it listed, and their receipts carry the addresses from the newest manifest. So the witnesses pick up the new address list from whatever beacon or mirror is still answering.

A beacon is the cheap way to make that work. It's a few kilobytes on a free or cheap static host, on a different domain and at a different registrar from the main site. It holds no works and no media, so it costs almost nothing to serve and gives nobody much to complain about. After a move, the owner republishes the manifest to the beacon along with the new host, and the witnesses find the new address on their next poll.

**Finding a moved site.** A subscriber or recommender who can't reach any address they know fetches receipts from the witnesses named in the site's log. They take the newest manifest any of those witnesses has seen and try the addresses in it. Whatever answers gets checked like any other manifest: it has to be signed by the current key and list the address it was fetched from.

**A follow only moves with corroboration.** A crawl moves a subscription or recommendation to a new address only if the site's current manifest lists that address *and* at least one witness's receipt does too. A thief with a stolen site key can sign a manifest listing his own address and get a sybil site to link to it. What he can't do is get that address into an honest witness's receipt for a manifest newer than the owner's. Sites with no witnesses don't get automatic moves, and anyone following them has to update the address by hand.

How a move plays out:

- **A beacon or mirror survives.** This is the normal case. The owner republishes to a new host and pushes the new manifest to whatever is still standing. Witnesses pick it up, and everyone else finds the site through them.
- **Nothing survives.** The owner tells their witnesses the new address through whatever channel works, and the witnesses follow it there. There's no way around this without a central index, and there isn't going to be one.
- **The key was stolen first.** Until the owner rotates, the thief can publish manifests listing his own addresses. After the rotation, those manifests are signed by a key the log no longer names, and witnesses stop receipting them.

Readers who only know a site by its domain don't follow a move. That covers bookmarks, feed readers, and links in old emails. If the creator still has the old domain, they can redirect it. If they don't, they tell readers by email and through bridges. That's why email matters for recovery as much as for newsletters.

If someone else takes over an old address, the vouch stays with the ID. The newcomer at that address gets nothing from edges that named the previous owner: no entry in the map, no hop distance, and no crawl of its own recommendations.

## Members

A site can be shared, like a collaborative comic, a publication with several writers, or a channel with co-hosts. Each member generates their own key on their own machine and accepts an invitation. The site key signs a membership grant for the member's key, and the member countersigns it, so a site can't list someone who didn't agree to it. The owner never holds members' private keys and can't impersonate them. Works are signed by whoever wrote them. The owner can publish or remove a member's work but can't edit it.

**Revoking a member stops their new work, not their old work.** The manifest keeps the former member's grant, marked as ended, along with digests of the work records they'd published up to then. Those works stay up, and anything new the former member signs doesn't count. Taking down old work is a separate step the owner has to choose to do.

**The owner's build is the gate.** Members don't publish to the host. The owner's `mm build` decides what goes into the site, and only the owner has upload credentials. Signatures can't stop someone with those credentials from changing the HTML a browser shows, so members must never have them. If a member did have them, revoking that member means revoking the credentials at the host too. How members get their signed works to the owner's build isn't designed yet.

## Threat model

It covers lost devices, stolen devices, and compromised hosts (which hold no keys). It covers hijacking, including a thief showing an old log to someone meeting the site for the first time, as long as at least one of the site's witnesses can be reached.

It doesn't cover legal compulsion, and that's on purpose. A court can order someone to hand over their keys or use them. That's enforcement aimed at a person through due process, which is the whole point.

It also has gaps:

- A newcomer cut off from every honest witness falls back to trusting whatever it sees first, flagged as unwitnessed. Witnesses moving makes this happen more often as logs age.
- There's a window between a rotation and the witnesses' next poll.
- A leaked recovery sheet. Whoever has it can fork the log, and there's no rule for settling the fork.
