## ◆ Release: `develop` → `main`

<!-- Open with: gh pr create --base main --head develop --template release.md -->

<!-- Title: "Release vX.Y.0: <headline>" for a feature release (bump X or Y).
     Leave the version out of the title for a patch: main releases the
     latest version with Z + 1 on its own. -->

### What's going out

<!-- The PRs merged into develop since the last release, e.g. "- Standing links (#2)". -->

-

### Pre-launch checklist

- [ ] Every PR in this release was merged into `develop` with green checks
- [ ] Full CI passes here: Linux, macOS and Windows tests, govulncheck, wiki build, CodeQL
- [ ] README status and roadmap updated (milestone, ✅ marks)
- [ ] `docs/DESIGN.md` roadmap and decisions log up to date
- [ ] Screenshots still match the game (`make screenshots` if not)
- [ ] The GitHub milestone for this release is closed

### After merge

1. The **Release** workflow tests, tags the version, and publishes the binaries; the **Wiki** job republishes the manual.
2. Bring `develop` up to `main` with a sync PR.
