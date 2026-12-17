# Readers, discovery, and comments

## Reaching readers

A site is useful the day it's published. It doesn't need a network to exist first. Readers show up the ways they always have:

- **Links and search engines.** Every work is a static HTML page with OpenGraph tags.
- **Feeds.** Every site publishes an Atom feed of its works, with a paged archive (RFC 5005). Readers can subscribe without an account.
- **Email.** Email is the core of Substack, and a static site can't send it. The creator plugs in a sending service they pick and can swap out later: a newsletter service like Buttondown, a self-hosted list manager like listmonk on their own server, or an RSS-to-email service. The subscriber list is personal data, so GDPR and similar laws fall on the creator. Email is also how a creator who loses their domain tells readers where they went. Whether email is in v1 is still open.
- **Bridges.** `mm` announces new works on Mastodon and Bluesky and brings replies back as comments.
- **Recommendations.** A creator's recommendations show on their site, like Substack's recommendations or an old blogroll.
- **Importers** that turn Substack, Medium, WordPress, ComicFury, and YouTube exports into signed works. Nobody moves without bringing their archive, so this is probably the biggest adoption lever there is.

It's lo-tek on purpose, and timeliness isn't a goal. Comments and recommendations arrive on a schedule, minutes to hours later. There's no push, because WebSub needs a hub, and a hub is a backend.

Some things creators expect, they won't get: platform-scale discovery algorithms, and analytics beyond what the host's access logs show. Say that up front instead of promising substitutes.

## Planetary, universe, multiverse

There are three scopes, so it's always clear whose content is meant:

- **Planetary:** a creator's own site and the sites a few recommendation hops out from it. That's what `mm` crawls, and the record of what it found is the site's **planetary map** (`mm directory` in the PoC).
- **Universe:** every Merrymakers site. Nobody has a map of it and the project never will. Indexers that anyone can run might approximate one.
- **Multiverse:** other networks like Bluesky, Mastodon, and YouTube. They're reached through bridges and importers and never crawled.

## Recommendations and crawling

Every site is a curator. Recommendations are the blogroll and webring rebuilt on signed data. They're public, and once someone archives them they're permanent. The wizard says so. A creator who wants to keep an eye on a site without vouching for it can put it on a private local list instead.

`mm` crawls outward from the creator's recommendations to build the planetary map: what's nearby, who recommends it, and how many hops away it is. The map is where a creator finds others to recommend, and where reader clients get suggestions from. Crawling is plain HTTPS polling of static files, the same way a feed reader works. It's also what keeps moves, witnesses, and stale-log checks working.

- **Neighborhood crawl.** `mm` walks a few hops out on a schedule and verifies every manifest and key log. Recommended sites get polled every few minutes and distant ones every few hours. Crawlers fetch only manifests, key logs, receipts, and feeds, using conditional requests (ETag, `If-Modified-Since`), so an unchanged file costs a tiny "not modified" response. They never download media from sites the owner hasn't approved.
- **Crawl limits.** A manifest's recommendations tell every crawler what to fetch, which makes them an amplification vector. So crawlers follow only the first 256 edges in a manifest, fetch at most 1,000 origins per crawl, fetch each origin once, and drop edges that aren't bare origins. They refuse loopback, private, link-local, and carrier-grade NAT addresses, checked after DNS resolution so a public name that points inward gets refused too. The exception is a crawling site that itself lives on one of those addresses, which the demo does. The specific numbers are guesses.
- **Islands.** Sites with no edges can be found by indexers watching Certificate Transparency logs or scanning Common Crawl for the manifest path. That's work for indexers, not for individual sites. Anyone can run an indexer, and the project will never run the official one.
- **Unlisted sites** are plain static sites. They publish pages and media but no manifest, key log, receipts, or signed records, so crawlers have nothing to find. They give up everything that depends on the key: there's no ID, nothing survives a move, there are no witnesses, there are no recommendations in either direction, and nothing can be verified. Listing the site later publishes the manifest and key log, and the identity starts then. Unlisted doesn't mean private. Certificate Transparency logs, shared links, and pattern-matching (like hash-named `content/` paths) will all turn it up.

Each site a crawler polls sees the crawler's IP, which is no more than visiting the site would show. No IP is ever exposed to third parties or peers. That's also why there's no BitTorrent, DHT, or swarm. Those expose every participant's IP to everyone else, and a reader who seeds becomes a host with all of a host's exposure.

## Listings and thumbnails

When a creator's map or a reader's suggestions show another site's work, it looks like a video listing: title, creator, time, thumbnail. The text comes from the work's signed record. The thumbnail is the one real image, so:

- **It's hotlinked, never copied.** The reader's browser loads it straight from the creator's site. No other site fetches, stores, or serves it.
- **It's hidden for strangers.** Thumbnails show for sites the reader subscribes to or the creator recommends. Sites further out get a text-only listing with a "show thumbnail" button.
- **Bait outs itself.** Hiding thumbnails by default removes the payoff for shock and bait thumbnails. When one the reader chose to reveal turns out to be bait, offer "hide this site" or "block" right there. Blocks are keyed to the site's ID, so they survive moves, and published block lists pass them along.

## Comments (not designed)

Creators expect comments, and most commenters don't have a site of their own. This is the least finished part of the design. These are candidate ideas, and none of them are decided:

- **Comments are signed records,** made with a reader key. Each one names the site ID, the work ID, the comment it replies to if any, a display name, the text, and the date. Comments are text only, never media.
- **One key per site, unlinkable across sites.** A creator can recognize and block a commenter on their own site, but nobody can stitch one reader's comments together across sites. **Where that key lives is unsolved.** Deriving every site's key from one reader seed needs the reader web app, because a comment form on one creator's domain can't read storage on any other domain. A key the form creates in the browser is per-site for free, but it's gone when the reader clears site data or switches devices.
- **The creator approves and the creator's site publishes.** Approved comments are static files next to the work. They get mirrored with the site and survive moves. The creator can approve or remove a comment but never edit it, since editing would break the commenter's signature. Approving a comment means choosing to carry it.
- **Pre-moderation by default, probably.** New comments wait for the creator's approval at the next build. Commenters the creator has approved before can be published automatically. Comments show up on the next publish, minutes or hours later.
- **How comments arrive is pluggable,** because a static site can't receive anything:
  - **Replies imported from Mastodon or Bluesky.** The creator announces a work there and the replies show up as comments. There's no server, and readers use accounts they already have. Imported replies aren't signed by the reader. They link to the original reply instead. Still undecided: `mm` pulls them at build time, so the creator approves them, or JavaScript on the page fetches them in the reader's browser, so no build is needed but the creator approves nothing.
  - **A small optional inbox** the creator runs on a VPS or as a serverless function. It accepts signed comments and holds them for review. It never publishes anything itself.
  - **A third-party form service,** which the creator picks and can swap.
  - **Responses from other Merrymakers sites,** found by crawling and shown separately.

None of this is the prior restraint the design is against. That's a platform's classifier deleting speech under its terms. A creator choosing what goes on their own site is the ownership this whole thing is about. The tool provides moderation tools, not a default classifier.

Spam has no cost barrier, since reader keys are free. It's held back by pre-moderation, blocking by key, rate limits on the inbox, and maybe a small proof-of-work stamp. Creators' sites are the sybil anchor for recommendations, because they sit on a paid domain and paid hosting. Readers have no anchor like that, which is why comments are moderated by the creator instead of ranked by some trust graph.

A comment form that signs in JavaScript is also the protocol's second implementation, which makes the [parsing problem](open-problems.md#signed-json-parses-differently-in-different-languages) urgent.

## Clients

Most readers never install anything. They read in a browser and subscribe by feed or email. A reader web app would add:

- **Subscriptions** kept on the reader's devices or synced encrypted, and never published. What you read is your business.
- **Filtering** with block lists and labelers the reader subscribes to, plus thumbnail preferences (always, never, or per site).
- **Reader keys** for commenting, if comments end up needing them.
- **Verified reading:** works rendered from their signed source, and verified video playback.

Without a client, a site shows its owner's defaults: thumbnails from sites the owner recommends, and hidden thumbnails for everyone else.

Clients, ordered by how hard they are to take away:

| Client | Who can remove it |
|---|---|
| Any browser, reading the site directly | Nobody |
| `mm` serving a local reader on localhost | Nobody |
| Installable web app (PWA) hosted on any domain | That domain's host, and anyone can host another copy |
| Browser extension | Chrome Web Store, Mozilla signing, Apple |
| Native mobile app | Apple, Google Play, and more and more Google's developer verification for sideloaded apps |

Build the web app first, and make it good enough that losing a native app is only an annoyance. A store removal should cost readers a convenience, never their subscriptions or block lists.

## Content labels

Labels matter to creators: adult comics, horror, spoilers. They copy the usual patterns from Bluesky labels and Community Notes, with no attempt to improve on them.

- **Self-labels.** Creators label their own works however they want.
- **A small core set plus free-form labels.** The core set (adult, sexual, violence, gore, spoilers, flashing images) is something clients can filter on consistently.
- **Third-party labels.** Anyone can publish signed labels about other sites' works. Readers subscribe to the labelers they trust. Every label shows who applied it.
- **Labels and blocks are separate.** Labels say "this is X," and the reader's rules decide whether to show, blur, warn, or hide. Blocks say "never show me this," by site, by member, by keyword, or by label.
- **The default is to show everything.** There's no default labeler, because a default labeler is just a curator again.

Labels help readers filter. They don't satisfy age-verification laws, which fall on the creator.

Still open: a malicious labeler can smear a site, for example by tagging it as CSAM. The tools to deal with that exist. Labels are signed and attributed, readers can unsubscribe, labels can be shown with their source, and other labelers can publish counter-labels. Where those tools should sit hasn't been decided.

## Handles

People are addressed as `user@domain`, like email and Mastodon. `bea@bobsite.com` is a member of Bob's site.

- **The handle is a pointer and the ID is what counts.** If the site moves, the handle changes and the identity doesn't.
- **It has to match both ways.** A handle only counts if the site's manifest lists the member and the member's key claims the handle.
- **WebFinger is a problem.** Mastodon resolves handles with `/.well-known/webfinger?resource=acct:...`, and static hosts mostly ignore query strings, so one file answers for every handle. That's fine for single-member sites. Shared sites need a workaround before an ActivityPub bridge will work.

## Direct messages

There aren't any and there won't be. Draft statement:

> Merrymakers has no direct messages, and won't. Everything on a Merrymakers site is public. For private conversation, we recommend Signal: it's end-to-end encrypted, run by a nonprofit, and collects as little about you as it can. It isn't perfect, but it is doing the best anyone is doing. If you want people to reach you privately, put your Signal username on your profile.

Profiles get an optional Signal username field.

## Nothing is private

Draft statement:

> Everything you publish with Merrymakers is public. There are no private posts and no subscriber-only mode; paid extras belong on your payment platform. An unlisted site is harder to find, but not hidden: anyone with the address can see all of it, and addresses leak. Don't publish anything you need to keep private.

## Features at a glance

| Feature | Approach | Status |
|---|---|---|
| Articles | Markdown files, signed at build | Drafted |
| Comics | Image pages in series and chapters, with navigation, an archive page, transcripts, and alt text | Easy once works are signed |
| Video | MP4 at 720p and a poster, chapters, WebVTT captions, HLS later, a media CDN strongly recommended | v1 scope open |
| Series, playlists, pins, tags | Fields in the site's own feeds | Easy |
| Edits and deletes | New revision, or removal plus a tombstone. Nobody can be forced to forget a copy they already downloaded, and the docs say so | Easy |
| Comments | See above | Not designed |
| Recommendations | Signed edges in the manifest, shown on the site | Built in the PoC (as follows) |
| Newsletters | A sending service the creator picks; feeds always work | In v1 or not: open |
| Bridges | Announce on Mastodon and Bluesky, import replies | Planned |
| Support links | Labels and URLs in the signed manifest, per member on shared sites | Easy |
| Importers | Substack, Medium, WordPress, ComicFury, YouTube | Probably the biggest adoption lever |
| Link previews | OpenGraph | Easy |
| Search | Search engines index the HTML; a static in-site index built at publish time; indexers anyone can run | To design |
| Content labels | See above | Direction set, policy open |
| Your YouTube channel | Listings from the creator's own channel feed, with YouTube's embedded player. No scraping, which breaks YouTube's terms. `mm` fetches the feed because YouTube's feeds don't send CORS headers | Maybe, for people leaving YouTube |
| Analytics | Host access logs, owner only, nothing public | Owner only |
| Live streaming | Needs a real-time ingest server | Maybe an optional module, outside the static model |
| Paid posts | On the creator's payment platform | Out of scope |
| DMs, timelines, counts, reposts, trending, stories | See [why](why.md#what-it-isnt) | Not built, on purpose |
