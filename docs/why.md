# Why

This is for writers, cartoonists, and people who make video. A creator runs a tool on their own computer, answers some questions, and ends up owning the whole thing: their works, their archive, the comments they chose to keep, and the creators they recommend. It all lives on hosts they picked and can leave.

Nobody has to give them permission, and there's no EULA that changes every quarter. The owner answers to the law, not to a platform's terms. That applies in both directions. Whatever the law puts on publishers is on the owner, the same as for any self-hosted site: age verification for adult content in some places, copyright notices, obligations that come with a site that has members. The tool doesn't make any of that go away and shouldn't be sold as if it does.

This isn't about dodging the law, and enforcement has to keep working. It just has to go through due process aimed at a specific site and a specific person, the way it did back when shutting someone up took a warrant and a judge. What I'm designing against is prior restraint by private automation, where a classifier deletes something before anyone reads it, under a ToS, and nobody is accountable for it.

The rule I keep coming back to is that **removing speech should be per-item, done by a human, attributable, and on the record.** You can go after a site and shut it down. You can't go after the mechanism.

## What it isn't

It isn't a social network. The biggest risk to the design is drifting into one anyway.

- The unit is a work on a creator's site: an article, a comic page, a video. It isn't an account, and it isn't a stream of short posts.
- Creators publish and readers read. Readers subscribe, comment on works, and pay creators they like. Creators recommend other creators.
- Conversation happens under a work and is moderated by whoever made it. There's no shared timeline where anyone can reply to anything.
- Readers find things through links, search engines, feeds, email, recommendations, and posts on networks that already exist. They don't find them through a feed somebody ranks.

What I borrowed and where from:

- Substack: newsletters and creators recommending each other.
- Medium: long-form reading.
- ComicFury: series, chapters, and archive navigation.
- YouTube: channels, chapters, and captions.
- Blogs: feeds and comments.

These are left out on purpose: a global timeline or firehose, follower or like counts or any other public score, reposts and quote posts, trending lists, "For You", a composer built for short posts, stories, and DMs (use Signal, see [readers](readers.md#direct-messages)).

To decide whether a feature belongs, ask whether it would make sense on a creator's own website if no platform existed. If it only makes sense inside a shared timeline, it's out. Bluesky and Mastodon are places to reach readers, not models to copy.

## Principles

1. **Tool, not service.** The project never operates anything. That means no phone-home, telemetry, license check, registry, relay, or index, and no money flowing through it. Anything the project runs is a chokepoint and something to subpoena. The one exception is that the project might run a few [witnesses](identity.md#witnesses), on the same terms as anyone else. A witness can't forge, block, or hide anything, and losing one censors nothing. Project witnesses are never a default.
2. **Accountability stays where it already is.** Every site sits on a rented domain and rented hosting, paid for through accounts the registrar and host already know about. That's the legal trail, and it's spread across lots of competing companies. The project never holds anyone's identity.
3. **Identity belongs to the user.** It comes from keys they generate, not from domains or accounts someone else can revoke.
4. **Hosts carry and readers filter.** Nothing on the publishing side scans or judges content, with one narrow exception ([CSAM](law-and-money.md#csam)). Readers decide what they see of other sites.
5. **Each host carries only what its owner chose to carry.** That includes comments. This is what keeps "the risk is yours" honest.
6. **Call it ownership, not evasion.** *MGM v. Grokster* turned on how lawful software was marketed. The pitch is "own your site outright," and it should stay that way.
7. **The server is a dumb mirror.** All signing happens on the owner's machine. Any host that serves files can serve the site, and none of them has any authority over it.
8. **Claim exactly what it does.** It doesn't remove the hosting leash. It makes getting yanked survivable: a takedown by one company should cost some downtime, not the site, its identity, or its readers.

## The chokepoints

| Layer | Who holds the leash now | What this does about it |
|---|---|---|
| Naming | ICANN, registrars | Identity is a key. The domain is just the current address. |
| Hosting | Hosts, CDNs, cloud AUPs | Signed static files on any web or S3 host, one-command recovery to a second host, beacons, optional mirrors, a media CDN for video. All disposable. |
| Discovery | Algorithms, app stores | Links, search, feeds, email, creator recommendations, bridges. No algorithm we run. |
| Reading | Platform apps | Every site works in any browser. A reader app is a convenience, not a requirement. |
| Email | Newsletter platforms | A sending service the creator picks and can swap. Feeds work without one. |
| Payments | Visa, Mastercard, PayPal, Stripe, and everything built on them | Not solved, and the design doesn't claim to solve it. Creators link to several services and can swap them. Losing one costs that income, not the site. |
| Law | The publisher's jurisdiction | Untouched on purpose. Enforcement goes after the site and its owner. |

## Who it's for, honestly

Setting this up takes a domain, a host account, API tokens, witnesses you've arranged with, and a paper recovery sheet. That's fine for technically comfortable independent creators and a lot to ask of everyone else. The wizard should be built for that first group, and the pitch should say so. Money isn't really the barrier, since creators already pay for Ghost Pro or give Substack 10%. Setup is.

## Why not Ghost, WordPress, or PeerTube

I haven't written this up properly yet ([open problems](open-problems.md#no-why-not-x)). Ghost federating over ActivityPub is the closest thing out there. What's different here is that there's no server at all, identity survives losing both the host and the domain, and recommendations work without a platform behind them. Whether that's different enough is a fair question.
