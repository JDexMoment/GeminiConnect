---
name: Release SEO & Maintenance Checklist
about: Run this checklist with every new AgyConnect release
title: "chore(release): post-release SEO & docs checklist for vX.Y.Z"
labels: ["documentation", "release"]
---

## Release Maintenance Checklist

Complete these items for every tagged release:

- [ ] **Problem-focused bilingual release notes:** Verify the GitHub Release body has the direct download table (English & Persian) and highlights fixed errors (`UNSUPPORTED_LOCATION`, `HTTP 403`, `400 FAILED_PRECONDITION`).
- [ ] **Docs schema & sitemap:** Update `"softwareVersion"` in `docs/index.html` to match the new release tag and update `<lastmod>` in `docs/sitemap.xml` for modified pages (CI `docs-seo-audit` enforces `softwareVersion`).
- [ ] **About & README sync:** Ensure the GitHub repository **About** description, topics, and all `README*.md` files reflect any new features or CLI flags.
- [ ] **Comparison page review:** Review `docs/compare.html` if AgyConnect or any listed alternative (`agy-unlock`, manual VPN, API proxies) has changed.
- [ ] **Test direct download links:** Verify all `releases/latest/download/...` links in `README.md` (Windows Setup/Portable, macOS `.dmg`, Linux `.tar.gz`) download the expected files cleanly.
