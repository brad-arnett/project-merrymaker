# Open problems

These are the things I know are broken, missing, or undecided, roughly worst first. Most of them came out of an adversarial review in late October 2026, and the rest turned up later. If you find something that isn't on this list, that's the most useful thing you could send me.

Severity: **critical** threatens the central claims, **high** is exploitable or blocks a stated goal, **medium** weakens a guarantee, **low** is a rough edge.

## Before anything goes public

### Nobody has decided what v1 is

**High.** Video, email newsletters, and comments are each open, and between them they decide whether v1 is "articles and comics," "a Substack replacement," or "a YouTube replacement." You can't really evaluate the design without at least a tentative answer. Pick one, even provisionally.

### No legal review

**High, and it blocks release.** See [law and money](law-and-money.md#legal-exposure). This covers copyright notices, shared sites under the UK Online Safety Act and the EU DSA, comments, age verification, and whether individual sites can get CSAM hash lists at all. Both the review and the hash-list question block any public release.

### No protocol spec

**High.** The protocol only exists as Go code and prose. Manifests, key logs, receipts, work records, comments, and the parsing rule below all need a written spec before a second implementation shows up, and the comment form or reader web app will be one. Changing the protocol is cheap now and expensive once real sites exist.

### Signed JSON parses differently in different languages

**High as soon as there's a second client.** Go's `encoding/json` matches field names case-insensitively and lets the last duplicate win. So `{"id":"VICTIM","ID":"ATTACKER"}` reads as ATTACKER in `mm` and as VICTIM in JavaScript code reading `.id`. A test during the review confirmed it.

The fix is a protocol rule that verifiers reject duplicate keys, keys that differ only in case, and unknown keys in signed payloads. `mm` would enforce it with a token-level check, or with `encoding/json/v2` if that's stable in whatever Go release we target. The alternative is to switch to a canonical encoding like deterministic CBOR.

### Works aren't bound to their site, and membership needs no consent

**High.** In the PoC, a post's signature covers its slug, title, author name, author key, date, and body, but not the site. A member list is just names and public keys, and listing someone needs nothing from them. So a stranger's site can list Bea's public key as a member and republish her signed posts as its own. A test during the review confirmed it.

The fix is drafted: work records that name their site ([publishing](publishing.md#signed-works-drafted-not-built)) and membership grants the member countersigns ([identity](identity.md#members)). Two decisions are pending: whether the tool writes an `id:` line into the author's file, and whether a work can ever belong to more than one site.

### Witness address hints live in the key log

**High, and it needs a rethink.** Witnesses are named in the key log by ID plus an address hint, and only a rotation signed with the recovery sheet can change that list. So when a witness moves, every site it witnesses has to dig out its paper recovery sheet. The other option is to find the witness through *its* witnesses, which just pushes the same problem back a step. Moving is cheap for the witness and expensive for everyone it serves.

It's also a security hole, not just a cost. A newcomer finds witnesses using the hints in the log it's checking, and when the log is stale, the thief picked that log. He'll serve the oldest one he holds a key for, because its hints are the most likely to point at witnesses that have since moved or shut down. If none of them answer, the crawler fails open and accepts his log as unwitnessed. So first-contact protection against any key that was ever stolen gets weaker every time a witness moves, and the thief only has to wait. Keeping receipts at old addresses "for a while" doesn't help, because the thief can wait longer than that.

That points at assumptions the design never spelled out. How stable is a witness expected to be? Is a witness's ID enough on its own to find it? The trust decision (who my witnesses are) should need the recovery sheet, but the locator (where they are right now) arguably shouldn't. And how does a site notice its witness list has gone stale? Settle these before building beacons or the wizard's witness setup, because the answers might change the key log format.

### A leaked recovery sheet starts a race nobody can settle

**High.** If someone has seen your recovery sheet, they can sign a rotation at the same point in the log that you can. Both rotations are valid. `mm rotate -new-recovery` doesn't fix that, because the rotation it makes is signed with the same leaked key the attacker has. All it does is put your rotation in the race. Nothing decides which fork wins. Crawlers with history keep whichever one they saw first, and a newcomer takes whichever fork the first witness to answer has receipted (`fetchReceipts` doesn't compare witnesses against each other). Witnesses would end up holding evidence of the fork, but there's no rule for what anyone does with it.

As it stands, a leaked sheet means you probably lose the identity. KERI has rules for settling this kind of fork, and they're worth stealing. Otherwise the docs should say outright that the sheet is the identity and a leak is unrecoverable. In the meantime, rotating with `-new-recovery` is still the right thing to do, because it helps if you get there first.

### No "why not X"

**Medium.** The first question anyone will ask is why not Ghost, WordPress, PeerTube, WriteFreely, or an existing comic host. Ghost federating over ActivityPub makes it the closest competitor. The argument for this design is no server at all, identity that survives losing both the host and the domain, and recommendations with no platform behind them. It needs a proper write-up.

## Not designed yet

### Comments

**High.** See [readers](readers.md#comments-not-designed). Open questions:

- Where reader keys live. Either the reader web app holds a seed, or each site's form makes its own key in the browser, which is lost when the reader clears site data.
- Whether imported Mastodon and Bluesky replies are fetched at build time or in the reader's browser.
- Whether a creator-run inbox is acceptable, and whether to start with it or with imported replies.
- Whether pre-moderation is the default.
- Linkability. Signed comments made with one reader key would link that reader's whole comment history across every site, for anyone who bothers to collect it.

### Email

**High for the Substack use case.** Is email in v1, and which route does the wizard offer first? See [readers](readers.md#reaching-readers).

### How members hand work to the owner

**Medium.** Nothing is designed. It could be a shared folder, email, a git repo, or an inbox like the comment one. Whatever it ends up being, the owner's build has to check the member's signature and current grant before including anything.

## Video and other ways to lose money

### Spikes, volume, and verified playback

**High for the YouTube use case.** The stopgap is in [publishing](publishing.md#video): a shared host with bandwidth included as the default, 720p, a strongly recommended media-only pull CDN, and recovery to a second host. Still open:

- A creator who declines the CDN keeps the risk that a viral video gets their account suspended at the moment of peak attention.
- Wherever bandwidth isn't included, volume costs land on the creator, and nothing estimates them per video yet.
- Verified playback needs chunk or segment hashes in the records, plus a service worker or MSE player. It matters less in v1, with one host and no third-party mirrors.
- Nothing here is built: SFTP publishing, `.htaccess` generation, media hostnames, player fallback.

### Denial of wallet

**High for video.** The direction is set ([publishing](publishing.md#denial-of-wallet)). Still open:

- Which CDNs actually enforce a hard cap, and what status they return when capped, so the player can tell a cap from an outage. Doing that reliably across providers without a server is its own problem.
- A shared host with no CDN under attack doesn't produce a bill, but it probably gets suspended, and recovering to a second host just moves the target. Should the wizard warn harder, or keep video off the origin entirely?
- Which shared hosts allow `mod_ratelimit` from `.htaccess`, which CDNs offer per-IP limits, and how to keep the list of AI-scraper user agents current without the project running a feed of it (which would break principle 1).
- Some providers bill per request. The wizard should prefer providers that don't, or count requests toward the cap.
- None of it is built.

## Leftovers from things that are mostly solved

Moves, first-contact stale logs, and hijacking after a takedown were the critical and high findings in the review. They're designed and built in the PoC ([identity](identity.md)). What's left over:

- **The rotation window.** Between a rotation and the witnesses' next poll, a newcomer can still accept the stale log.
- **Cut-off newcomers.** Someone who can't reach any honest witness accepts the stale log, marked unwitnessed. That's the fail-open choice. I think it's the right one, but it is a choice.
- **Nothing survives a move.** With no beacon and no mirror, a site is only found if the owner reaches their witnesses some other way. There's no fix without a central index.
- **Beacons are a small platform dependency.** Which free hosts work as beacons, and should the wizard set up two? They aren't built either.
- **Readers who only know the domain** (bookmarks, feed readers, email links) don't follow moves. Email and bridges are the answer, which is part of why email matters.
- **No witnesses means no automatic moves.** Edges to those sites have to be updated by hand.
- **Witness housekeeping isn't built:** publishing fork evidence, keeping receipts up after being removed, and warning owners whose witnesses have gone quiet.
- **Witness signatures don't do anything.** This one is mostly good news. A receipt is only useful because it holds the site's own signed key log and manifest, and those verify on their own. Anyone holding Bob's event-1 rotation can show that his event-0 log is stale, whether a witness signed it or not. Fork evidence, meaning two rotations signed with the recovery key, also proves itself, and no verifier looks at the receipt's date. So a witness is really a mirror of a site's key log at an address the log names, and the signature is ceremony. The design could drop it, along with re-signing receipts after a witness rotates its own key (`publishReceipts`) and checking a witness's key log before reading its receipts. Before ripping it out, check whether anything planned (quiet-witness warnings, fork evidence) needs a witness to be accountable for what it published.

## Privacy

### Recommendations are public; reading and commenting must not be

**Medium.** Recommendations being public is the point. Three things have to stay private, though:

- Reader subscriptions. The design keeps them on the reader's devices or syncs them encrypted. Not built.
- Commenters across sites. See comments above.
- Creators who want to crawl a site without vouching for it. That needs a private local allowlist kept separate from recommendations. The code change is small.

Creators should be told plainly that their recommendations are public, and permanent once archived.

## Adoption

### Growth

**High.** Measured against creator platforms rather than social networks, most of the old objections go away. A site is useful the day it's published, and creators bring their own audiences. What actually decides growth is importers, reaching readers through RSS, email, Mastodon, and Bluesky, and creators recommending each other. What creators won't get is algorithmic discovery or real analytics, and the pitch should say so.

### The audience doesn't match the requirements

**Medium.** Making shared hosting the default helps, since it includes the domain and HTTPS, and `.htaccess` handles CORS. Recovery-first also beats "set up several mirrors." But a creator still needs a domain, host credentials, witnesses to arrange, and a paper sheet, and losing both the sheet and the key loses the identity forever. Using several devices needs shared crawl state, or each device is a first-time crawler. The first users will be technically comfortable indie creators. Build for them and say so.

### Smaller undecided things

- **Is the creator's app the actual tool?** A desktop or mobile app that writes, signs, transcodes, and uploads would do most of what `mm` does. It might be the real "tool on your own computer," with `mm` as the command-line version. It would need device keys (granted by the site key and revocable) and shared crawl state.
- **Search.** What the in-site static index covers, and what an indexer publishes.
- **Label policy.** What to do about mislabeling and smears.
- **Rotation and member keys.** `mm rotate` doesn't rotate member keys, and in the PoC they sit on the same machine. The real fix is device keys and invitations.
- **The name,** and the tagline.

## Rough edges in the proof of concept

**Low.**

- **Crawl limits are hardcoded.** The 256-edge and 1,000-origin caps are guesses. Crawlers can't coordinate, so a popular site gets polled by its whole neighborhood and pays for the egress. Measure on a realistic graph and make the caps tunable.
- **Planetary maps grow forever.** Entries a crawl can't reach are kept on purpose, so the stale-log record survives, and nothing ever prunes them. One option: drop entries that haven't been seen for a year and that the owner doesn't recommend, but keep a compact log position for anything that was ever followed.
- **No proxy support.** `mm` uses its own HTTP transport so it can refuse private addresses, and it ignores `HTTP_PROXY` and `HTTPS_PROXY`. Supporting proxies would mean checking the proxy's target, not the proxy itself.
- **Local sites can crawl local addresses.** The demo needs this. A real site on a LAN loses the protection.
- **Restoring from a backup** republishes an old manifest sequence number, and crawlers that saw a newer one refuse it. Recovery from backup needs a way to jump the number forward.
- **Receipts are as big as manifests,** up to 1 MB for a site with a long recommendation list, and a witness keeps one for every site it witnesses.
- **Unwitnessed sites get re-asked on every crawl,** which costs extra fetches each time.
- **Post signatures aren't checked by anyone but the owner.** Crawlers only fetch manifests and key logs. The only thing that verifies a post is the owner's own `mm build`, checking files already on the owner's machine. So "every post is signed by its author" proves nothing to anyone else yet. Together with posts not being bound to their site, post signing is the least proven part of the PoC.
- **Rotations don't prove possession of the new site key.** Nothing is signed with the new key, so an owner could rotate to a public key they don't hold and lock themselves out. It only hurts the owner, but a signature from the new key on the rotation event would close it.
- **Member revocation isn't built.** There's no `mm member -remove` and no ended grants. The PoC publishes only current members' posts, which is the opposite of the behavior the design decided on.
- **Test gaps.** Nothing covers member filtering in `loadPosts`, `mm follow` and `mm unfollow`, `mm witness`, or `mm rotate -witnesses`. `demo.sh` exercises them but doesn't assert anything.

## If I were picking the order

1. Rethink witness address hints, and decide what happens when a recovery sheet leaks. Either answer might change the key log.
2. Decide what v1 is, including whether email is in it.
3. Bind works to sites, attachments and video included, and start the spec with the strict-parsing rule before the comment form becomes a second implementation.
4. Design comments, including unlinkable reader keys, and how members hand work to the owner.
5. Write the "why not."
6. Get the legal review before anything goes public.
7. Then `mm build`: split signing from serving, add hash-named `content/`, and publish over `rclone`. After that, a provisioning slice (Porkbun plus a shared host over SFTP, a beacon, a recovery host, and a media CDN), one importer (Substack or ComicFury), and the reader web app.
