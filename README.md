# merrymakers

Take back your fucking internet.

This is a design for publishing like Substack, Medium, ComicFury, or YouTube without any of them. Creators publish signed static files to whatever host they rent. A site's identity is a key log, not a domain. When a host or registrar drops you, you lose some hours, not your site, your name, or your readers. There's no server, and nobody runs anything, including me.

## Steal this

I'm not going to get around to building all of this. If you want to, go ahead. Take the design, take the code, rename it, ship it. You don't need to ask. It's MIT licensed. I'd rather it existed than be mine. If you do build it I'd like to hear about it, but that's not a condition of anything.

What I want from reviewers is to hear what goes wrong. [docs/open-problems.md](docs/open-problems.md) lists the problems I know about. I'm more worried about the ones that aren't there.

## What's here

```
docs/why.md              what it's for, what it isn't, the principles
docs/identity.md         keys, key event logs, witnesses, moving a site
docs/publishing.md       static sites, hosts, video, CDNs, denial of wallet
docs/readers.md          feeds, recommendations, crawling, comments, labels
docs/law-and-money.md    enforcement, CSAM, payments, legal exposure
docs/open-problems.md    what's broken or undecided, worst first
poc/                     Go proof of concept of the identity, witness, and move parts
```

If you have ten minutes, read the short version below and then open-problems.md. If you have an hour, read identity.md. It's the part that's actually built, and it's the part I'd most like someone to break.

## The short version

- A site is a directory of static files, signed on the owner's machine. Any host that serves files can serve it. Hosts never hold keys.
- A site's ID is the digest of the first event in a signed key event log (KERI and did:plc did this first). The log uses pre-rotation, so a stolen site key can be rotated out with a paper recovery sheet, and the thief can't rotate you out.
- Witnesses are other sites that publish signed receipts saying how far into your log they've seen. Someone who has never seen your site uses them to tell a stale log from a current one. People who lose track of you after a move ask them where you went.
- Creators recommend each other with signed edges, and `mm` crawls a few hops out from those. That's the whole discovery story. There's no feed, no ranking, and nothing gets counted.
- It's not a social network. No timeline, likes, follower counts, or DMs. The unit is the work: an article, a comic page, a video.
- The project never runs a server and never touches money.

## Words

The PoC predates some renaming. Where the code and the docs disagree:

| Docs | Code | Meaning |
|---|---|---|
| work | post | an article, comic page, or video |
| recommendation | follow | a signed, public edge from one site to another |
| planetary map | directory | what a site's crawl has found |
| subscription | (none) | a reader's private list of sites they read |

## Run the proof of concept

Needs Go 1.24 or later. Stdlib only.

    cd poc
    go test ./...
    ./demo.sh          # sites on localhost:8081-8094, runs a scenario, exits
    ./demo.sh --keep   # same, but leaves them up to poke at

The demo covers witnesses, a recommendation chain, a crawl, a site that moves and has its old address squatted, and a stolen key that gets rotated out. [poc/README.md](poc/README.md) says what it does and doesn't prove.

## Status

There's a design and a proof of concept. Nothing is deployed. There's no setup wizard, no `mm build` that uploads anywhere, no video, and no comments. Comments aren't even designed yet.

## On tooling

AI tools were used during development of this design for both formatting and the proof of concept code.

Implementation of this project is in no way contingent on the usage or availability of AI tools, and no valid implementation of this project should inherently require the usage of such services.
