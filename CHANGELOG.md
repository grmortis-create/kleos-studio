# Changelog

Each release has a section `## <version> - <date>`. The studio shows the
section in "What's new" after an update, and the GitHub release uses it as
its notes. Add the section before you run `scripts\release.ps1 <version>`.

## 1.0.3 - 2026-10-28

- **What's new**: after an update, the studio shows this list of changes one time.
- **Version in the sidebar**: click it to open "What's new" again.
- **Reload prompt**: an open browser tab shows "Reload" when the studio was updated in the background.
- **Activity log**: automatic updates are written to the activity feed ("Updated Kleos Studio automatically").
- The studio checks for updates every hour (before: every 6 hours).
- Release notes on GitHub now come from this changelog.

## 1.0.2 - 2026-10-27

- **Videos, Shorts or both**: choose which uploads an audit reads, and how many (10 to 200).
- The choice is remembered for each creator and used again by re-audits and automatic re-audits.
- **Audit options** button next to Re-audit on the creator page.
- **Greek Radar** scans can read long videos, Shorts or both.
- **Settings → YouTube**: "What to audit" sets the default for new creators.
- Rescore keeps the same set of uploads that the last audit read.

## 1.0.1 - 2026-10-27

- **Clickable social links**: plain-text handles such as "Instagram: name" become full links.
- Tracking and redirect links (l.instagram.com, youtube.com/redirect) are cleaned.
- Wrong labels are fixed, for example an "Instagram" line with a TikTok link.
- Missing accounts are added under the existing social block.

## 1.0.0 - 2026-10-27

- First release of Kleos Studio: audits with 1-10 scores for titles, thumbnails, descriptions, tags and links.
- Creator profiles, Greek Radar, leads, AI hub (API and CLI), arena, client briefs, creative lab and Shorts clips.
