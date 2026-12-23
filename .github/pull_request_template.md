Fixes #<issue>
<!-- One plain line per issue, exactly "Fixes #123" (no bold, no colon), so GitHub closes it on merge. No issue: "Fixes: none". -->
**Security implication:** <one line; can be "none — pure refactor / CSS / docs">
**Consumer-verified:** <file:line citation if this PR specifies a wire surface; "n/a" otherwise>
**Mockup:** <link to the signed mockup or its Sign-offs card if UI-touching; "n/a" otherwise>

## What this changes

<2-3 sentence summary. Active voice. Focus on the WHY not the WHAT.>

## Why

<Link the issue. Cite an ADR or a tenet if one decided the approach.>

## Test plan

- [ ] Local verification step 1
- [ ] Local verification step 2
- [ ] CI passes (lint, tests, build)
- [ ] If UI-touching: verified in browser; mockup behavior matches; reduced-motion respected

## Tenet self-check

- [ ] T-B1 security: PR considers auth/input/validation impact (or declared n/a above)
- [ ] T-B2 plugin isolation: no plugin's slug or routes written out in another plugin (`tools/check-plugin-isolation.sh`); no new cross-plugin imports
- [ ] T-B3 production UI: any UI change has transition + loading + error states; accessibility considered
- [ ] T-B4 dual-audience docs: any doc changed serves both humans and AI sessions

## Stop-and-flag

If during review you find this PR violates a tenet that the author missed, flag it explicitly in a review comment citing the tenet by number.
