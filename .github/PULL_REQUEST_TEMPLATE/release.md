## ◆ Release: `develop` → `main`

<!-- Open with: gh pr create --base main --head develop --template release.md -->

**Version to tag after merge:** `v0.0.0`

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

1. `git checkout main && git pull`
2. `git tag -a vX.Y.Z -m "Star Bridge vX.Y.Z: ..." && git push origin vX.Y.Z`
3. The **Release** workflow tests and publishes the binaries; the **Wiki** job republishes the manual.
4. Fast-forward `develop` to `main`.
