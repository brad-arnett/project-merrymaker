# mm: the proof of concept

About 2,500 lines of Go, stdlib only. It proves out the identity, witness, and move machinery from [identity.md](../docs/identity.md) on localhost. It does not prove that anyone would use this, or that it even _should_ be used.

It's older than the current design, so its "follows" are recommendations, its "directory" is the planetary map, and its posts are minimal signed text rather than real works.  I'll try to update it when I have time.

## Run it

    go test ./...
    ./demo.sh          # runs the scenario and exits
    ./demo.sh --keep   # leaves the sites up on localhost:8081-8094

`demo.sh` builds `./mm` and writes everything under `./demo/`, both gitignored. It wipes `./demo/` at the start of every run.

## Commands

```
mm init -name NAME -url URL [-member NAME] [-witnesses URL,...] DIR
mm member DIR NAME              add a member (author) key to a site
mm post [-author NAME] -title TITLE DIR < body.txt
mm build DIR
mm serve DIR [URL]              serve DIR/public at the site's URL or a mirror
mm follow DIR URL|NAME|ID       recommend a site (a signed edge)
mm unfollow DIR NAME|ID
mm seturl DIR URL               move the site to a new address
mm mirror DIR URL               add an address that serves the same files
mm rotate [-new-recovery] [-witnesses URL,...] DIR
                                replace the site key using the recovery key
mm witness DIR URL              agree to witness a site
mm crawl [-hops N] DIR          discover sites, then poll witnessed sites
mm directory DIR                list discovered sites
```

## What the demo does

1. Wendy and Walt stand up sites to act as witnesses.
2. Alice, Bob, Carol, and Dave create sites naming Wendy and Walt as witnesses. Bob's site is shared with Bea, and each of them signs their own posts. Dave keeps a mirror. Wendy and Walt agree to witness all four and poll them.
3. The sites recommend each other in a chain. Alice crawls and finds sites two and three hops away, then recommends Dave from her map.
4. Dave's host drops him and he comes back at a new address. His witnesses pick up the new address from his mirror. Mallory grabs Dave's old address. Alice's crawl finds Mallory where Dave used to be, asks Dave's witnesses where he went, finds him, and moves her edge because the witnesses confirm the new address. Nobody re-links Dave by hand, and Mallory gets nothing.
5. Bob's laptop is stolen, so the thief has his site key. Bob rotates with his recovery sheet and his witnesses see the rotation. Alice sees the same identity and keeps her edge.
6. The thief serves a copy of Bob's site with the stolen key and the old log. Alice refuses it based on her own history. Carol has never seen Bob, and she refuses it because his witnesses have already seen past it. The thief tries to rotate with a key of his own, and that's refused because it wasn't committed in advance.

## Tests

- `kel_test.go`: rotations keep identity, stolen site keys can't rotate, tampered events, stale and forked logs, one recovery sheet across rotations, replacing a sheet.
- `crawl_test.go`: manifest rollback, address takeovers, crawl fan-out limits, origin normalization, refusing private addresses.
- `witness_test.go`: stale logs at first contact, finding a moved site through its witnesses, refusing a move no witness confirms, manifests across a rotation, receipts that don't hold together.

## Shortcuts it takes

- The site key and recovery seed sit in `keys/` as plain files. There's no keychain.
- Member keys live on the site's machine, so a thief who took that machine can still sign as the members after a rotation. `mm rotate` warns about this. Nothing can remove a member yet.
- Post signatures are only checked by the owner's own build, since crawlers never fetch posts. In the demo, "every post is signed by its author" proves nothing to anyone else yet.
- Posts aren't bound to their site, which is a real hole ([open problems](../docs/open-problems.md#works-arent-bound-to-their-site-and-membership-needs-no-consent)).
- The site key signs wherever `mm build` runs. Signing isn't split from serving.
- Mirrors are the same directory served on a second port.
- Not built: beacons, media hostnames, SFTP or any upload, `.htaccess` generation, display-size images, spending caps, fork evidence from witnesses, keeping receipts after a witness is removed, warning about quiet witnesses.

## What the review caught and fixed

| Problem | Fix | Test |
|---|---|---|
| Manifests could be rolled back | Manifests carry a rising `seq`, and maps refuse anything lower | `TestManifestRollbackRefused` |
| A site the crawl refused or couldn't reach lost its map entry, so its next stale log counted as first contact | Unreached entries are carried forward | `TestManifestRollbackRefused` |
| Tenants on path-shared hosts could claim each other's addresses | Addresses must be bare origins | `TestOriginURL` |
| Whoever took an old address got hop 1 and had its follows crawled | Skipped entirely when the ID doesn't match the edge | `TestTakeoverSkipped` |
| A manifest could aim every crawler at arbitrary URLs, including localhost, private networks, or a victim server | Edges must be bare origins, each origin is fetched once, fan-out is capped, private addresses are refused after DNS | `TestCrawlFanoutLimited`, `TestPublicAddr` |
| Every rotation needed a new recovery sheet | Recovery keys derive from one seed with HKDF, and `-new-recovery` replaces the sheet | `TestRecoverySheetSurvivesRotation`, `TestNewRecoveryReplacesSheet` |
| First-contact stale logs, finding moved sites, hijacking after a takedown | Witnesses, address lists, receipts, a first-contact check, moves only with witness confirmation | `TestWitnessRefusesStaleLog`, `TestMovedSiteFoundThroughWitnesses`, `TestMoveNeedsWitness` |
| A dishonest witness could block a site by claiming a later event than existed (found while building witnesses) | Receipts carry the site's signed documents, not numbers | `TestReceiptMustBeConsistent` |
| A thief could sign manifest 999 before a rotation and lock the owner out afterward (found while building witnesses) | Sequence numbers are compared only within the same key log event | `TestManifestAfterRotation` |
