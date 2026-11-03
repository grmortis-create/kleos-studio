# Instagram + TikTok in ViewForge

The **Social** tab of a creator rates their Instagram and TikTok presence on the
same 1-10 scale as the YouTube rubric: profile, bio, links, captions, hashtags,
format, cadence, engagement and cross-platform consistency, with a fix and the
sources for every failed rule, per-post scores and AI rewrites of the bio and
captions (re-scored before they are shown).

Code: `internal/social` (clients, export parsers, rubric, prompts),
`internal/store/social.go`, `internal/api/social.go`,
`web/src/pages/creator/SocialTab.tsx`, `web/src/components/social/*`.

## 1. Four ways to get the data

| Way | Instagram | TikTok | Needs | What you get |
|---|---|---|---|---|
| **Connect** (OAuth, the creator signs in) | Instagram API with Instagram Login | Login Kit for Desktop | your developer app; the creator is a tester (development mode) or the app passed review | profile, latest 50 posts with counts; Instagram also private insights (reach, shares, saves, watch time) and 28-day account totals |
| **Look up** a public profile | Business Discovery (through the agency's own Facebook-Login account) | **not possible** | Facebook app + the agency's Instagram professional account linked to a Facebook Page | profile + 25 latest posts with public likes / comments (Business and Creator accounts only) |
| **Import** the data export | "Download your information" (JSON) | "Download your data" (JSON) | nothing (no developer app, no review) | profile, all posts with captions and dates; Instagram creator exports also hold per-post insights; TikTok exports have likes but no views |
| **Enter manually** | ✓ | ✓ | nothing | what you type: username, name, bio, link, followers, posts / captions |

Be honest with clients about the gaps:

* Instagram **personal** accounts have no API at all (Basic Display ended
  2024-12-04). They can only import their export or type their data.
* TikTok has **no** official way to read an account that did not sign in
  (the Research API is for academic research; scraping breaks the developer
  terms). Prospects on TikTok: ask for the export or enter the data by hand.
* Meta's reference marks `caption` and `media_product_type` of the media list
  as *Facebook Login only*. ViewForge asks for them and falls back when Instagram
  refuses; captions then come from Business Discovery (when the agency account
  is connected) or from an import.

## 2. The OAuth relay (needed for Instagram and Facebook)

Meta only redirects to **HTTPS** addresses. ViewForge runs on plain
`http://127.0.0.1:7654`. The relay is a single static page
(`docs/oauth-relay/index.html`, no dependencies, no cookies, no tracking)
that you host on any free HTTPS static host:

1. ViewForge sends `redirect_uri=<relay URL>` and puts its local callback
   (`http://127.0.0.1:<port>/api/social/oauth/instagram/callback`, taken from
   the address you opened the studio with) inside the signed `state`.
2. Instagram / Facebook redirect to the relay with `?code=…&state=…`.
3. The relay decodes the state, and redirects **only** if the return address
   is `127.0.0.1` or `localhost` (any port); otherwise it shows an error.
4. ViewForge verifies the state's HMAC signature and its one-time nonce, then
   exchanges the code using the same relay URL as `redirect_uri`.

The code is useless without your app secret, which never leaves ViewForge.

**Host it for free (pick one; ViewForge does not create anything for you):**

* *GitHub Pages*: create a small **public** repository (e.g. `kleos-relay`),
  add `index.html` from `docs/oauth-relay/` at the root, then Settings →
  Pages → Deploy from branch → `main` / root. The relay URL is
  `https://<user>.github.io/kleos-relay/` (keep the trailing slash).
* *Cloudflare Pages*: Workers & Pages → Create → Pages → Upload assets →
  drop the `oauth-relay` folder. The URL is `https://<project>.pages.dev/`.

Put the URL in **Settings → Social → OAuth relay URL** and register exactly the
same string as the redirect URI in the Meta apps (Meta compares it exactly; the
dashboard may add a trailing slash).

Without a relay ViewForge uses its own callback URL directly. Whether Meta accepts
`http://localhost` depends on the app and its mode (the dashboard says local
redirects are allowed in development mode only; Instagram Login is not
documented) - the UI says so.

If the studio itself is served over HTTPS (a reverse proxy or tunnel), ViewForge
uses its own HTTPS callback and no relay is needed.

## 3. Instagram app (Instagram API with Instagram Login)

1. <https://developers.facebook.com/apps> → Create app → use case *Manage
   messaging & content on Instagram* → type Business.
2. Instagram → *API setup with Instagram login*: copy the **Instagram app ID**
   and **Instagram app secret** (not the Facebook app id) into Settings → Social.
3. *Set up Instagram business login* → Business login settings → OAuth
   redirect URIs: the relay URL (or the callback ViewForge shows).
4. Permissions: `instagram_business_basic`, `instagram_business_manage_insights`.
5. App roles → Roles → **Instagram testers**: add each creator's username.
   The creator accepts in the Instagram app (Settings → Website permissions →
   Apps and websites → Tester invites). Up to 50 testers (500 with a verified
   business) while the app is in development mode.
6. Creators who are not testers need **Advanced Access**: App Review +
   Business Verification, a privacy policy URL and a Data Deletion Request URL
   (a page that explains how to ask the agency to delete the data; in ViewForge:
   Disconnect → "Remove the data").
7. The creator's account must be a Business or Creator account.

Tokens: the code becomes a 1-hour token, then a 60-day token. ViewForge renews it
(it must be at least 24 hours old) on every refresh, in the background when the
tab is opened and a week has passed, and through `Server.SocialMaintenance`
(see the wiring notes). A token that was not renewed for 60 days expires; the
account then shows "connect again".

## 4. Facebook app for Business Discovery (prospect look-ups)

Business Discovery reads public data of **other** Business/Creator accounts
through the agency's own Instagram professional account:

1. Link the agency's Instagram professional account to a Facebook Page
   (Instagram → Settings → Accounts Center, or the Page's settings).
2. Create (or reuse) a Meta app with *Facebook Login for Business*; add the
   relay URL as a Valid OAuth Redirect URI.
3. Permissions: `instagram_basic`, `instagram_manage_insights`,
   `pages_show_list`, `pages_read_engagement` (Standard Access is enough for
   your own account; Pages owned through a Business portfolio may also need
   `business_management`).
4. Settings → Social: Facebook app id + secret, then **Connect the look-up
   account** (admins only). ViewForge stores the long-lived user token (60 days,
   then connect again) and the Page token, encrypted.

Rate limit: 200 calls per hour × daily active users of the app. Personal,
private and age-restricted accounts cannot be looked up.

## 5. TikTok app (Login Kit for Desktop)

1. <https://developers.tiktok.com> → Manage apps → Create app → platform
   **Desktop**.
2. Add **Login Kit**; scopes `user.info.basic`, `user.info.profile`,
   `user.info.stats`, `video.list`.
3. Redirect URI: `http://127.0.0.1:7654/api/social/oauth/tiktok/callback`
   (the port is required; TikTok also allows a wildcard port,
   `http://127.0.0.1:*/api/social/oauth/tiktok/callback`). Only `127.0.0.1` and
   `localhost` are accepted, so connect TikTok from the studio computer.
4. Copy the **client key** and **client secret** into Settings → Social.
5. **Sandbox**: add up to 10 target accounts (TikTok accounts you can sign in
   with) - no review needed. Production needs a verified website, a demo video
   and TikTok's rule that apps "must not be for private or personal use".

ViewForge uses PKCE with the **hex**-encoded SHA-256 challenge TikTok's desktop
flow requires. Access tokens last 24 hours and are renewed on use; the refresh
token lasts 365 days and may rotate (ViewForge stores the new one). Cover image URLs
expire after 6 hours. Rate limit 600 requests per minute per endpoint.

## 6. Data exports (no developer app)

**Instagram** (Accounts Center → Your information and permissions → Export your
information → Create export → the profile → Export to device → *All available
information*, *All time*, format **JSON**). It arrives by e-mail / notification
within minutes to a few days; the download link expires after a few days.

**TikTok** (Profile → ☰ → Settings and privacy → Account → Download your data
→ *All data*, format **JSON** → Request data; download it from the *Download
data* tab when it is ready, usually within a few days, available for about 4
days).

Upload the ZIP (up to 200 MB) or one JSON file in the Social tab. ViewForge reads
only:

* Instagram: `personal_information.json` (username, name, bio, website, whether
  a profile photo exists), `posts_N.json`, `reels.json`, the creator-insights
  files under `past_instagram_insights/` (likes, comments, reach, saves, shares,
  plays, durations), and the *number* of entries in `followers_N.json` /
  `following.json`. Meta's broken text encoding (UTF-8 bytes as `\u00XX`) is
  repaired.
* TikTok: `ProfileMap` (username, nickname, bio, likes received, follower
  count) and the own `VideoList` under *Posts* / *Videos* (date, link, likes,
  caption). Follower lists are only counted.

Messages, comments, searches, watch history, likes, contacts, login and device
data, ads, shop and payment data are never decoded, and e-mail, phone, birth
date and gender fields are ignored. Exports carry no post ids: imported posts
get `t<unix time>` ids and are matched to posts ViewForge already has by publish
time (±2 minutes). HTML / TXT exports are refused with a clear message.

## 7. The rubric

`GET /api/social/methodology` lists every rule (id, element, label, impact,
weight, rationale, pass criteria, fix, sources). Scores use the YouTube curve:
`1 + 9 · r^1.5`, capped at 6.9 with one failed high-impact rule and 4.9 with
two. Post elements (caption, hashtags, format) are scored per post and averaged
over the latest 24 posts. Element weights in the overall score: profile 0.14,
bio 0.12, links 0.10, caption 0.14, hashtags 0.08, format 0.12, cadence 0.10,
engagement 0.12, consistency 0.08 (ViewForge defaults).

Highlights (sources in the methodology):

* Instagram search matches usernames, names, bios, captions, hashtags, places
  → topic keyword in the Name, bio and first 125 characters of the caption.
* Hashtags: Instagram 1-5 (hard cap 5 since 2025-12-18, no #explore / #reels);
  TikTok 2-3 relevant (cap 5).
* Reels ≤ 3 minutes (longer ones are not recommended to new audiences); 15-90 s
  sweet spot; 9:16. TikTok: 15-30 s (engagement) or 120-180 s (views); 9:16;
  > 60 s for Creator Rewards (10K+ followers).
* Cadence: Instagram 3+ posts a week, TikTok 2+ (Buffer, 2025).
* Engagement: Socialinsider 2026 benchmarks by length - Instagram (likes +
  comments) / followers 0.15-0.35 %, TikTok (likes + comments + shares) / views
  4.2-6.0 %. Watch time, likes per reach and sends per reach (Mosseri 2025) are
  reported for connected accounts but not scored (no official threshold).
* Bios: Instagram 150, TikTok 80 characters; TikTok website link from 1,000
  followers or a business account; direct links (no shorteners, no links that
  open other apps).
* Cross-platform: same handle as YouTube and the other app; Instagram → YouTube
  (and TikTok), TikTok → YouTube, YouTube → both (the official socials).

Topic keywords come from the creator's YouTube channel keywords, category and
the top terms of the audited videos; matching ignores accents and case,
tolerates inflection (συνταγή / συνταγές) and Greeklish spellings. When the
creator has no YouTube data yet, the account's own recurring hashtags are used.

Unverified / heuristic parts are low impact or not scored: profile photo
(only a missing one counts), the 40-character bio floor, the 125-character
caption fold (a Meta ads guideline), and covers measured on the thumbnail image
when Instagram does not give the video size. Hooks, safe zones, watermarks,
audio and on-screen captions need the video itself and are not scored.

## 8. API

| Method | Path | Role |
|---|---|---|
| GET | `/api/social/status` | viewer |
| GET | `/api/social/methodology` | viewer |
| GET | `/api/social/oauth/{instagram,tiktok,facebook}/start?creatorId=&back=` | editor (facebook: admin) |
| GET | `/api/social/oauth/{platform}/callback` | public (signed state + one-time nonce) |
| DELETE | `/api/social/discovery` | admin |
| GET | `/api/creators/{id}/social` | viewer |
| POST | `/api/creators/{id}/social/discover` `{platform:"instagram", handle}` | editor |
| POST | `/api/creators/{id}/social/import` (multipart `file`, or JSON `{filename, data: base64}`; `?platform=`) | editor |
| PATCH | `/api/creators/{id}/social/{platform}` | editor |
| DELETE | `/api/creators/{id}/social/{platform}` (`?purge=1` removes the data) | editor |
| POST | `/api/creators/{id}/social/{platform}/refresh` → job `social` | editor |
| POST | `/api/creators/{id}/social/{platform}/rewrite` `{target: bio\|caption, postId?, language?, instructions?, count?}` → job `social` | editor |

Tokens are stored sealed (AES-GCM, like the Google tokens) in
`social_accounts.token`; app secrets are sealed in the settings and masked in
the UI.
