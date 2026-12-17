# Law, enforcement, and money

I'm not a lawyer. Nothing here should be read as if one wrote it.

## Enforcement model

- I'd like hosts to behave like common carriers and only remove things on a valid legal order. The tool can't make them do that. Hosts act under their own terms. What the tool can do is make leaving a host survivable.
- Takedowns should be specific, signed, and public, in the spirit of the Lumen database.
- No silent removal. A removed work's address should resolve to a notice saying who ordered the removal and under what authority.
- Copyright notices will be the legal process creators run into most: fan art, clips, quoted material. The same rule applies to them. For members' works and comments a creator carries, US safe harbor depends on having a registered DMCA agent and a working notice procedure. The wizard explains this.
- Moving a site after a ToS removal is a feature. Moving it to dodge a court order is the owner's legal problem. The tool can't tell the two apart, and the wizard says so plainly.

## Replication

Links, signed references, and metadata (title, creator, time) move between sites freely. Thumbnails are hotlinked. **Works are never copied between different owners' sites.** The only copies are an owner's own mirrors of their own site, plus the comments and member works the owner chose to carry. Each mirror is a separate host and needs its own legal order.

## CSAM

This will be the first thing anyone raises, so here's the answer up front.

1. **Nothing gets carried unless its owner chose it.** Works are never copied between owners' sites, and comments are text only, so nobody can end up hosting someone else's material by accident. What's left is an owner publishing it on purpose. That's a police matter aimed at a specific person, and the registrar and host can identify them.
2. **Suggestions are filtered by identity.** Sites on block lists the owner or reader subscribes to never appear in suggestions from the planetary map. Blocks are keyed to site IDs, so they survive moves, which domain blocklists can't do. No hashing or fetching is needed for this.
3. **Crawlers never fetch media** from sites the owner hasn't approved, and thumbnails are hotlinked and hidden for strangers. Downloading suspected material, even to check it, is legally risky in itself, so the system doesn't do it.
4. **Hash matching where content becomes yours to host.** When a member uploads to a shared site, the owner takes on the risk and already has the file. That's the one narrow exception to "no scanning on the publishing side": hash matching against a database of known illegal material only, logged, and with no classifiers.

In the US, 18 U.S.C. § 2258A requires providers who become aware of CSAM to report it to NCMEC, and it doesn't require them to scan. The catch is that PhotoDNA and the NCMEC hash lists are usually only available to vetted organizations. Individual sites may not be able to get them at all, which would make point 4 impossible. Find out before promising it.

## Money

- **The project never touches money.** It doesn't process, hold, or route payments, and it takes no cut of anything. That keeps it clear of money-transmission rules and weakens any *Grokster*-style argument that it profits from what gets published.
- **Creators link to whatever they use:** Patreon, Ko-fi, Liberapay, Buy Me a Coffee, a Lightning address, as many as they like. These are support links in the signed manifest, with separate links per member on shared sites. Because they're signed, a compromised host or mirror can't swap a creator's tip link for a scammer's without crawlers and clients noticing. Not built yet.
- **Paid extras live on the payment platform,** the way webcomics do it: the comic is free on the site, and early access and extras are on Patreon. There are no paywalls on the site.
- **Card-network rules still apply** to whatever platform a creator uses. This doesn't solve payment deplatforming and shouldn't claim to. Losing a payment platform costs that income, not the site, and a different link can go up the same day.
- **Developer donations** are fine. They're gifts to the developer, not payments through the system. Offer no perks that look like a service, and count on nothing from them. Mirror the source somewhere besides GitHub.

## Legal exposure

This design moves legal exposure onto owners. It doesn't reduce it. The parts I know about:

- **Copyright**, covered above.
- **Shared sites and comments.** A site with members might count as a "user-to-user service" under the UK Online Safety Act, or as a hosting service under the EU Digital Services Act. Pre-moderated comments on a creator's own works might be exempt in the UK, since the Act exempts services whose only user content is comments on the provider's own content. Confirm that before relying on it.
- **Age verification.** Laws in the UK, Australia, and many US states (more of them since *Free Speech Coalition v. Paxton* in 2025) apply to creators of adult comics and video no matter what the tool does. Content labels help readers filter. They don't satisfy these laws.
- **CSAM hash lists**, covered above.
- **"Hosts behave like common carriers"** describes what I want, not a mechanism anybody has.

Before any public release, the wizard's disclosures, shared sites, and comments need a real legal review covering at least the US, UK, and EU.
