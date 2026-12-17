# Publishing, hosting, and video

None of this is built yet beyond a local `mm serve`.

## Works

A work is an article, a comic page, or a video. Each one is a page anyone can read in a browser.

- **Articles** are Markdown files you edit in whatever editor you like, the way lotek (an existing static blog tool) does it.
- **Comics** are pages of images with optional text, grouped into series and chapters, with first, previous, next, and latest links and an archive page, the way ComicFury does it. Transcripts and alt text make them readable without the images.
- **Images.** `mm build` makes web-sized WebP or AVIF display versions, a few hundred KB for a comic page, and pages use those. Full-resolution originals are published only if the creator opts in, as a click-through download. Display versions and originals are both attachments in the signed record. This cuts serving costs about fourfold, for readers and attackers alike.
- **Videos** are transcoded on the creator's machine, with a poster image, chapters, and captions.
- **Series** are ordered collections: a comic, a newsletter's run, a playlist. Pinned works and tags are fields in the site's own feeds.

### Signed works (drafted, not built)

Every work is bound to its site by a signed record published next to it.

- **Sign what's published, at build time.** The author's file stays exactly as they wrote it. The record next to it holds the site ID, a permanent work ID, a revision number, the author and their key, and the digest of the file. Rendered HTML is never signed, because different renderers produce different HTML. Video is signed as the encodings readers actually download, because transcoding can't be reproduced exactly.
- **Media are attachments.** The record maps each file the work names (`cat.jpg`, `talk.mov`) to the published files, by digest and role. Large files get a hash per fixed-size chunk, so video can be verified while it streams. The record also carries a short summary for listings: title, date, duration, poster.
- **Edits** raise the revision number. Unpublishing a work publishes a tombstone in its place.
- **A work only counts on its own site,** and only from an author the site's manifest lists: a current member, or a former member for the works recorded when they left. Nobody can republish your signed work as their own. The PoC doesn't do this yet, and that's a real hole.

Still to decide: whether the tool may write an `id:` line into the author's file, and whether a work can ever belong to more than one site.

Signatures protect crawlers, mirrors, and reader clients. They don't protect someone reading the HTML in an ordinary browser. A compromised host can change a rendered page and the browser won't notice. It can't change the signed source or record without being caught, so any client that renders from the source is fine.

## What a site looks like

```
site/
  .well-known/merrymakers.json            signed manifest
  .well-known/merrymakers-kel.json        key event log
  .well-known/merrymakers-witness/...     receipts, on sites that witness others
  feeds/works.xml                         Atom feed of works
  feeds/archive/...                       older entries, paged (RFC 5005)
  posts/<slug>.md                         the author's file, as written
  posts/<slug>.md.sig                     signed work record
  posts/<slug>.html                       rendered page
  comments/<work-id>.json                 approved comments, signed by their writers
  content/sha256-<digest>.<ext>           images, video, posters
```

- **Media files are named by hash.** Each file in `content/` is named by its SHA-256 digest, and signed records refer to it by digest and size. A copy fetched from any mirror can be checked against the record, so a mirror can't swap in a different file. Names never change, so browsers and CDNs can cache everything forever, and identical files are only stored once. Deleting a work removes its `content/` files only if no other work uses them.
- **Anything a browser can display, people can save.** Preventing that takes DRM, DRM takes a license server, and a license server is a backend. Being downloadable is also what makes mirroring work. The wizard tells creators this plainly.

## Hosts

There's no single upload method. `mm` uses the most reliable and secure one the host offers: SFTP or rsync over SSH before FTPS, the S3 API on object storage, and never plain FTP. `rclone` already handles all of these, and native uploaders can come later.

- **Shared web hosting** (DreamHost and the like), over SFTP or rsync, the way lotek deploys. **This is the default.** You get a custom domain and HTTPS without needing anything in front of the host, and many plans include bandwidth, which matters a lot for video. These hosts run Apache, so `mm build` writes an `.htaccess` file that sets content types, CORS, and caching.
- **S3-compatible object storage.** S3 is a protocol, not just Amazon: Backblaze B2, Hetzner, DigitalOcean Spaces, Scaleway, Wasabi, Cloudflare R2, and MinIO all speak it. Most buckets can't serve a custom domain over HTTPS on their own, so the wizard puts a CDN or a small Caddy VPS in front.

Boring details that will bite:

- Every file has to be served with the right `Content-Type`, or browsers won't render pages or play video.
- Video seeking needs range requests. Apache and every major object store support them.
- Hosts and CDNs that "optimize" media by recompressing it break the digests. The wizard turns that off.
- Manifests, key logs, feeds, and records have to be served with `Access-Control-Allow-Origin: *` so web clients can read them. That's safe because everything is public and nothing depends on cookies. Never host anything that needs a login on a site's domain.

Amazon is supported but isn't the default. Supporting the S3 API costs nothing, and some people already have AWS accounts. But AWS bandwidth pricing is brutal for video, and AWS dropped Parler in 2021 at the same time as the app stores did. That kind of whole-stack pullout is what this design is built around.

## Surviving a host

The hosting leash can't be removed, only loosened. The goal is that a takedown by any one company costs downtime, not the site. The feature is quick recovery, not redundancy you pay for up front: one host, a fast way to leave it, and a beacon so clients can find the new address.

1. **Dumb mirror.** The real copy lives on the owner's machine. Losing a host means losing a cache.
2. **Recovery in one command.** The wizard saves credentials for a second host ahead of time. When the first host drops the site, `mm` republishes the same signed files to the second host and pushes the new manifest to the beacon. Clients and other sites find the site by ID through the beacon and the witnesses ([identity](identity.md#addresses-and-moves)). Email and bridges reach readers who only know the old domain.
3. **A beacon on a different domain,** at a different registrar, so losing the main host or domain doesn't lose the address list.
4. **Mirrors are optional.** Full mirrors on other providers mean every one of those hosts has to act to take the site down. For text and images that costs pennies.
5. **Pick hosts on purpose.** Steer owners toward hosts that act on legal process rather than complaints, and toward hosts with bandwidth included for video. "Unmetered" plans come with fair-use limits, so the wizard shows each host's real terms. Spreading copies to survive a ToS removal is the design working as intended. Using them to dodge a court order is the owner's legal problem.
6. **Several domains** at different registrars, since a registrar can seize a domain. Losing an address is survivable when identity is a key.

Out of reach, and accepted as such: IP address allocation, network transit, the DNS root, and certificate authorities. They almost never act on content.

Self-hosting from home is out. Residential connections can't meet what people expect from page load times.

## Video

Video doesn't need a backend either. Streaming is just files plus range requests.

- **v1 is progressive MP4,** transcoded during `mm build` with `ffmpeg -movflags +faststart`, plus a poster image. It plays in a plain `<video>` tag and seeks with range requests. Encodings are cached by source digest and settings, so editing a description doesn't re-encode the video. Transcoding takes minutes to hours.
- **720p by default.** At about 2.5 Mbps it costs roughly half what 1080p does to serve, and most viewers won't notice. 1080p is an option, and adding a lower rendition for slow connections is cheap.
- **HLS soon after.** Segmented, multi-bitrate playlists, still static files. Safari plays them natively and other browsers use `hls.js`. Segments stop browsers from buffering far ahead, which cuts the waste from viewers who leave early. Each segment is a small file listed by digest, which makes verification easy.
- **Verified playback needs a player that checks.** The browser's built-in player doesn't verify anything. Checking chunk hashes while video streams takes a service worker or a Media Source Extensions player in the reader web app.

### Bandwidth is the actual problem

Storage is cheap. Serving video isn't, and spikes are what kill you.

- **Volume.** A 10-minute 720p video is about 190 MB, so 100,000 views is about 19 TB. On AWS egress at roughly $0.09/GB that's about $1,700. On a cheap CDN at $0.005 to $0.01/GB it's $100 to $200. On a host with bandwidth included it's nothing, until the fair-use clause kicks in. At 1080p every figure doubles. For a typical indie creator the numbers are small: a 14-minute 1080p video with 20,000 views, each about half watched, is about 5 TB over its whole life. That's $25 to $50 on a cheap CDN, and half that at 720p.
- **Concurrency.** Thousands of views a day is fine on one host. Thousands at the same moment isn't. A shared-hosting server usually has a 1 Gbps link shared with every other site on the box, which carries 200 to 400 simultaneous viewers on a good day. Several thousand viewers at 2.5 Mbps need more than 12 Gbps. The site stalls, the host's per-account limits trip, and the account gets throttled or suspended. You get removed for being successful, right when the most people are looking.
- **Abuse.** Anyone can pull the same video a million times to run up your bill. See [denial of wallet](#denial-of-wallet).

What makes this survivable: a pull CDN for media, strongly recommended for any site with video; the 720p default; HLS; and recovery to a new host if a spike gets the account suspended anyway.

A creator can optionally overflow to a platform copy. They upload a copy to YouTube or PeerTube and point the player at it during a spike. The signed original stays on their site, and the platform copy is only for distribution. That brings a platform dependency back, so it's the creator's choice and never a default.

Rejecting peer-to-peer has a cost. PeerTube absorbs spikes by having viewers share video with each other. This design doesn't, because that exposes every viewer's IP address to every other viewer. The price is that spikes get paid for in CDN capacity.

The wizard shows expected bandwidth costs for whatever host and CDN the creator picks. On shared sites, the owner pays to serve members' videos.

## Media hostnames and CDNs

A CDN in front of the whole site would be a single point of failure. If it went down or dropped the site, everything would be unreachable until DNS was pointed back. So a CDN carries media only, as a disposable cache.

- **The owner uses a media hostname of their own,** like `media.example.com`, aliased in DNS to a pull CDN. A pull CDN needs nothing but the origin's address. It fetches each file on the first request and caches it. Media files are named by hash and never change, so they cache forever and the origin serves each one roughly once per CDN location.
- **Everything else comes straight from the origin:** pages, the manifest, the key log, feeds, and records. If the CDN dies, the site stays up and only media gets slow.
- **The CDN is always on.** A pull CDN bills per GB served, not for being switched on. Switching it on only under load would need something watching traffic and editing DNS, and that's a running service.
- **The player falls back when the CDN fails, not when it's capped.** If the media hostname is down, the player loads the same file from the origin or a mirror. Records list digests, not hosts, so any copy that matches is valid. If the CDN refuses because its spending cap was hit, the player does *not* fall back ([below](#denial-of-wallet)).
- **Swapping CDNs is a DNS edit.** Nothing gets rebuilt and no links break. A CDN that drops a site has removed a cache, not a work.

For sites with video, the wizard proposes a CDN, explains what happens to a shared host during a spike and what the CDN costs, and makes declining it an explicit choice. It never sets one up without a spending cap. Sites with only text and images rarely need one.

A CDN holds no keys and nothing that isn't also on the origin, so it can't forge anything. It does see viewers' IP addresses, the same as the host does, and the wizard says so.

Use someone else's CDN. What a CDN actually sells is pooled capacity sized for all its customers' peaks at once. One creator can't build that, and the project won't run one. Creators can't act as each other's CDN either, because that would copy one owner's works onto another owner's host ([replication](law-and-money.md#replication)).

## Denial of wallet

Media billed per GB has no upper limit. Anyone can pull the same video over and over, from many machines, just to run up the owner's bill. A million pulls of a 525 MB video is about 525 TB. That's $2,500 to $5,000 on a cheap CDN and far more on cloud egress. Static files can't tell an attacker from an audience, so this can't be prevented. It can only be bounded.

**The rule: an attack costs a bounded amount of money and some video downtime, never an open-ended bill.** A shared host's fixed pipe already works this way. Metered services only work this way with a cap.

- **Every metered media service gets a hard cap.** The wizard won't set up a media CDN without one. It suggests a monthly limit, say ten times the expected monthly cost, using prepaid credit with auto-recharge off or a monthly bandwidth limit on the media zone, whichever the provider offers. Providers that offer neither aren't offered as a media CDN.
- **A cap trip isn't an outage.** A capped CDN refuses requests with a distinctive status code, usually 403 or 429 depending on the provider. The player reads that as "budget spent" and doesn't fall back to the origin. Falling back would send the whole attack to the origin. On a shared host that trips resource limits and probably gets the account suspended. On pay-per-GB storage like S3 or B2, it routes around the cap and the bill is unbounded again.
- **Never fall back to a metered origin,** even during a real CDN outage. The player only falls back to origins and mirrors with bandwidth included. Media on pay-per-GB storage is only ever served through a capped CDN.
- **What readers see:** the page, text, poster, captions, and comments all stay up, and the video says it's temporarily unavailable. If the creator keeps a platform copy, the player switches to it.
- **The owner gets warned.** The wizard sets a usage alert at a fraction of the cap, so the owner can decide whether a spike is an audience (raise the cap) or an attack (let it trip).

A determined attacker can always take a video offline for the rest of the billing period. They can't bankrupt the creator or take down the site.

How exposed a site is depends on the size of the whole archive, not of one file. A million pulls of one 500 KB comic page is half a terabyte, a few dollars. But a script can loop over every file as easily as over one, and a 500-page comic at 1 MB a page is about the size of one long video. Comics are safer in practice because their sites rarely need a CDN. On a host with bandwidth included, an attack risks suspension, not a bill. Some providers, like CloudFront and S3, also bill per request, which hurts when an attacker loops over thousands of small files. Prefer providers that don't.

### Abuse hygiene

Nothing on a static site stops a botnet. The cap is there for that. But host and CDN configuration, which is settings rather than a running service, stops cheap attacks and the abuse small sites actually see most: scrapers and other sites embedding your media.

On by default. `mm build` writes the `.htaccess` parts, and the wizard sets the CDN parts.

- **Serve less.** Display-size images, 720p video, and HLS so viewers who leave early stop downloading. This is the biggest lever, and it cuts costs for real readers too.
- **Throttle each connection** to about twice the video's bitrate, 5 to 6 Mbps for 720p. Playback isn't affected, but no single connection can pull at line speed. Apache's `mod_ratelimit` does this from `.htaccess` where the host allows it, and most CDNs have a per-connection limit.
- **Limit each IP** at the CDN to a handful of concurrent connections and a few hundred media requests a minute. That stops a script or a rented server, not a botnet. Shared hosts mostly can't do this.
- **Keep crawlers off media.** `robots.txt` disallows `content/`, and known AI-scraper user agents are refused in `.htaccess` and CDN rules. Scrapers are the biggest bandwidth drain on small sites right now. Polite ones obey `robots.txt`, and the rest at least get refused by name. Merrymakers crawlers never fetch media, so this doesn't affect them.
- **Hotlink protection on video and full-size images.** Requests whose `Referer` names another site are refused. Requests with no `Referer` are allowed, since privacy settings, feed readers, and direct links don't send one. Thumbnails and posters are exempt, because other sites' planetary maps and the reader app hotlink them. Scripts can forge the header, so this stops freeloaders, not attackers.

Options the wizard explains:

- **No originals.** Publish only video encodings and display-size images.
- **CDN bot challenges** on the media hostname only. They break feed readers, so never on the main site.
- **Geographic blocks** at the CDN. Blunt.
- **Manual IP blocks** with `Deny from` in `.htaccess`. Slow and free, and enough for one stubborn source.

Signed, expiring media URLs (CDN token authentication) are the usual fix elsewhere, and they aren't available here. Something has to mint a token each time a page loads, and that's a backend. Tokens minted at build time just get reused.

## Provisioning (planned)

The wizard asks questions, takes credentials for accounts the creator made themselves at a registrar and a host, and sets up the whole stack: the main host, a beacon, saved credentials for a recovery host, and a media CDN for video unless the creator declines. Creating the accounts stays manual. That's the sybil anchor and the legal trail.

Candidate providers, all to be checked against their current terms:

- **Shared hosting (the default):** DreamHost and similar. Check each one's fair-use terms for video.
- **Beacons:** any cheap or free static host on a different domain from the main site.
- **Pull CDNs:** Bunny.net (prepaid, roughly $0.005 to $0.01/GB in North America and Europe), KeyCDN, Gcore. Each one needs a real hard cap, so confirm how each enforces it. Cloudflare's free tier has historically restricted video.
- **Compute:** Hetzner, DigitalOcean, Vultr, Linode, OVHcloud, Scaleway, UpCloud.
- **Registrars:** Porkbun is the best fit, then Name.com, Dynadot, NameSilo. Namecheap's API is gated, and Cloudflare Registrar has historically had no registration API.
- **S3-compatible storage:** Hetzner (traffic included), Backblaze B2 (cheap egress through partner CDNs like Bunny.net), DO Spaces, Scaleway, Wasabi, Cloudflare R2 (no egress fees), AWS (supported, not the default).
- **Good fit on values:** NearlyFreeSpeech.NET acts on legal process, not complaints.
- **Not the default:** Cloudflare has dropped sites under public pressure. AWS has expensive egress and dropped Parler. Privacy registrars like Njalla register domains in their own name, which breaks the accountability chain.
- **Shortcuts for building it:** OpenTofu or Terraform providers, libdns, Caddy for automatic TLS.

Before the creator picks a provider, the wizard shows its AUP, its stance on takedowns, its bandwidth pricing, and its fair-use limits.
