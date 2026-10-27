# Kleos Studio - scoring methodology

Engine: `internal/scoring` (version `scoring.Version = 1`) and `internal/socials`.
Every rule below is also returned by `scoring.Methodology()` (one `model.Rule`
per check id), so the UI's Methodology page and this document come from the
same registry (`internal/scoring/methodology.go`).

## 1. How a score is computed

**Element score.** Each element (title, description, tags, thumbnail, links,
channel) is rated by weighted checks. A check earns `points = weight x ratio`
(ratio 0-1), and

    r     = earned / possible
    score = 1 + 9 x r^1.5                    (one decimal, 1.0 - 10.0)

  The curve keeps excellent work near 10 (r = 0.95 gives 9.3) but separates
  the middle (r = 0.8 gives 7.4, r = 0.6 gives 5.2), because many checks
  reward the absence of a mistake (no emoji spam, no ALL CAPS) and a linear
  scale made weak elements look "Decent".
- **Gates:** one failing *high-impact* check caps the element at 6.9 (it
  cannot be "Optimized"); two or more cap it at 4.9 ("Needs work").

- `pass` = the rule is met (usually ratio >= 0.85), `warn` = partly met,
  `fail` = not met, `info` = not applicable / no data. **Info checks have
  weight 0** and never move the score (e.g. chapters on a Short, duplicate
  detection without channel context, links not checked yet).
- Every check reports what was measured (`Detail`, e.g. "73 characters - likely
  cut off on mobile") and a concrete `Fix` in plain English (with Greek
  examples where useful).
- An element with no data is `Available = false` and is left out: tags when
  `!v.TagsKnown`, thumbnail when `v.Thumb == nil`, links for a Short with no
  links (Shorts description links are not clickable).

**Bands** (UI status): >= 8 good "Optimized", 6-7.9 warning "Decent",
4-5.9 serious "Needs work", < 4 critical. **Grades:** A+ >= 9.5, A >= 8.5,
B >= 7, C >= 5.5, D >= 4, F below.

**Overall video score** = weighted mean of the *available* elements, weights
re-normalized:

    overall = sum(w_e x score_e) / sum(w_e)   over available elements

Default weights (`DefaultWeights()`): title 0.28, thumbnail 0.28, description
0.20, links 0.15, tags 0.09. Title and thumbnail carry the most weight because
YouTube evaluates them together as the "packaging" that wins the click and the
watch time (YouTube's own A/B tool picks the winner by watch-time share); tags
get the least because YouTube says they "play a minimal role" in discovery.

**Channel score** (`ScoreChannel`):

    channel overall = 0.85 x mean(video overall) + 0.15 x channel element

Element means (title, description, ...) are averages over the videos where the
element is available. `Distribution[i]` counts videos with overall in
`[i+1, i+2)` (10 = last bucket). `IssueCount` = failing checks over all videos
plus failing channel checks. `TopIssues` aggregate each check id over the
videos (`Count` = videos with warn/fail, `Total` = videos where the rule
applied) and are sorted by `impact (high 3, medium 2, low 1) x Count`;
channel-level problems count as half of the analysed videos (fail) or a
quarter (warn) so that, e.g., "no business e-mail" ranks next to issues found
on many videos. Up to 12 issues are returned, each with a generic fix.

## 2. Key concepts used by many rules

- **Accent-, case- and script-insensitive matching.** Words are folded
  (accents removed, lower case, final sigma) and turned into a *match key*:
  Greek is transliterated to Greeklish and Latin spellings are collapsed
  (`th/8`, `ch/x/ks`, `h/y/i`, `w/o`, `ou/u`, `mp/b`, `nt/d`, `gk/g`, double
  consonants, `au/av/af`), then lightly stemmed (final `s` and vowels). So
  `μουσακάς`, `μουσακά`, `mousakas`, `MOUSAKA` and `musakas` all match, and
  Greeklish tags confirm Greek titles.
- **Main keyword.** The title phrase (1-3 content words, stopwords removed)
  best corroborated by the first tag (+5), any tag (+3), the first 150
  characters of the description (+2) or the rest of it (+1), the channel
  keywords (+1.5) and how many other channel videos use it (up to +1.5);
  longer phrases get +0.4 per extra word. At least 2 points are needed,
  otherwise there is no main keyword (the title rule then warns).
- **Above the fold.** The first 150 characters of the description (what search
  and the collapsed description show).
- **Channel template.** A description line is "template" when it appears in at
  least max(2, 30%) of the channel's *other* descriptions. When a video that is
  already in the context is edited (live preview), its stored text is
  subtracted first, so the draft is compared only with the other videos.
- **Canonical socials.** `Creator.Socials` (the profile edited by the agency);
  if empty, the social links of the channel's About section.
- **Greek channel.** `Creator.Language == "el"`, `Creator.GreekRatio >= 0.35`,
  or >= 35% Greek letters in the channel's titles. A video is treated as Greek
  when its title+description are >= 30% Greek, the channel is Greek, or its
  default/audio language is `el`.

## 3. Shorts

`v.IsShort` changes the expectations:

| Rule | Long-form | Shorts |
|---|---|---|
| title.length | 30-60 best | 15-60 best, > 70 warns |
| title.word_count | 4-12 | 2-12 |
| title.hashtags | <= 1 | <= 2 (#shorts is fine) |
| description.length | 150-250+ words | >= 20 words; empty only warns |
| description.keywords | 2-5 mentions | 1 mention is enough |
| description.hashtags | 1-3 | 1-5 |
| description.chapters | required >= 4 min | not judged |
| thumbnail.custom | required | not judged (Shorts feeds show a frame) |
| thumbnail.resolution | >= 1280 px wide, 16:9 | short side >= 640, vertical OK |
| thumbnail.text_size / text_amount / face_size / face_position | judged (custom thumbnails; frame grabs are info only) | info only (a frame of the Short) |
| thumbnail.text_consistency | judged vs the channel's long-form thumbnails | not judged |
| links.* | judged | presence/position/e-mail not judged (links are not clickable in Shorts descriptions since Aug 2023); wrong/broken links still reported |

## 4. Greek-market specifics

- **Greek + Greeklish.** Greeks search in Greek script and in Greeklish with
  several competing spellings (phonetic `xronia`, ELOT-like `chronia`,
  keyboard/visual `xronia` with `h` for η and `w` for ω); search engines treat
  Greeklish as a different language. Tags are the right place for these
  variants (YouTube says tags help with misspellings), so `tags.variants` asks
  Greek channels for at least one Greek-script and one Greeklish tag and
  suggests concrete spellings from `GreeklishVariants()`.
- **Accents.** Lower-case Greek words with 2+ syllables need a tonos
  (`title.accents`); synizesis words (ποιος, μια, για, δυο, γεια ...) are exempt.
  **Greek in capitals is correctly written without accents** - all-caps words
  are never flagged for missing accents (they may still be flagged by the ALL
  CAPS rule). The same applies to acronyms such as ΠΑΟΚ, ΑΕΚ, ΕΡΤ.
- **Greeklish titles** on a Greek channel warn (`title.script`); English titles
  are only noted (they may target an international audience).
- **Vocabulary.** Greek and English stopwords, CTA words (εγγραφή, συνδρομητής,
  κάνε like, σχολίασε, ακολούθησέ με, καμπανάκι, κοινοποίησε ...), power words
  (απίστευτο, μυστικό, αλήθεια, λάθη, κόλπα, δοκίμασα, πρώτη φορά, ...) and
  disclosure words (affiliate, χορηγία, διαφήμιση, χωρίς επιπλέον κόστος, ...)
  are matched accent-insensitively, Greek ones as word stems.
- **Greeklish transliteration** (`Greeklish()`): θ->th, χ->x, ψ->ps, ξ->ks,
  η/ι/υ->i, ω->o, ου->ou, αι->ai, ει->ei, οι->oi, μπ->b at word start / mp,
  ντ->d / nt, γκ->g / gk, γγ->ng, αυ/ευ->av/ev before vowels and voiced
  consonants, af/ef otherwise; letter case is preserved.

## 5. Socials (`internal/socials`)

- **Find / Extract** detect URLs with or without scheme (scheme-less hosts need
  a known TLD; without a path they need an unambiguous lower-case TLD, so
  "Thanks.It" or "ASP.NET" are not links), stop at Greek text glued to a URL,
  trim trailing punctuation and unbalanced brackets, and find e-mails (also
  `mailto:`). Duplicates are removed by normalized URL.
- **Classify** knows every `model.Plat*` platform (Instagram/instagr.am,
  TikTok incl. vm/vt short links, Facebook/fb.me/fb.com, X/Twitter, Threads
  .net/.com, YouTube @handle, /c/, /user/, /channel/ - video, Shorts, playlist
  and youtu.be links are YouTube with an empty handle, Discord, Twitch, Kick,
  Patreon, Spotify, LinkedIn, Snapchat, Pinterest, Telegram, WhatsApp,
  link-in-bio services, e-mail, merch shops, everything else = website).
- **Normalize** gives https, lower-case host without www/m, no trailing
  slash, no tracking parameters (utm_*, igsh, si, fbclid, feature, s/t on X
  ...), sorted query, canonical hosts (twitter->x, threads.net->threads.com,
  youtu.be->youtube.com/watch?v=).
- **Fix** (idempotent, byte-preserving): replaces a social link that points to
  another account with the canonical URL *only when the canonical account is
  not already linked* (otherwise it is a guest credit and is kept); never
  touches websites, shops, YouTube links or unknown links; removes links the
  health map reports broken (the whole line if what remains is only a short
  caption); appends a "📲 Ακολούθησέ με:" / "📲 Follow me:" block with the
  missing platforms in a stable order. 403/401/999 on bot-protected social
  sites and 429 anywhere are "unverifiable", never "broken".

## 6. Opportunity (lead value, 0-100)

    Opportunity = 100 x (0.30 audience + 0.30 weakness + 0.20 activity
                         + 0.10 reach + 0.10 greek)

- **audience** - subscribers on a log scale: 0 at 0, 0.1 at 1k, rising
  log-linearly to 1.0 at 10k, 1.0 for 10k-1M (the agency sweet spot), then
  decaying to 0.5 at 10M and 0.4 above (very large channels have teams).
- **weakness** - `(10 - overall) / 9` from the channel score (0.5 when not
  audited yet): weak optimization = more value the agency can add.
- **activity** - `0.6 x recency + 0.4 x cadence`. Recency of the last upload:
  1.0 within 14 days, 0.85 within 30, then linear to 0.4 at 90 and 0.1 at
  180 days, 0 after. Cadence: uploads per week capped at 1.0. Unknown values
  count 0.5.
- **reach** - median views / subscribers on a log scale from 0.5% (0) to 15%
  (1.0): an audience that still watches. Unknown = 0.5.
- **greek** - `GreekRatio / 0.7` capped at 1 (or language el 1.0, mixed 0.6,
  en 0.1, unknown 0.3).

Example: 120k subscribers, overall 3.5, uploads 1.5/week, last upload 5 days
ago, 12.5% views/subs, 90% Greek -> about 91.

## 7. Keywords

`Keywords(videos, limit)` tokenizes titles, tags and descriptions (links,
e-mails and template lines that appear in >= 50% of the videos are removed),
drops Greek/English/Greeklish stopwords and YouTube noise words, merges
accent/case variants and counts unigrams and bigrams (adjacent content words).
For each term: total `Count`, `Videos` containing it, `InTitle`, `InTags`,
`InDesc` (videos) and `AvgPerf` (mean `v.Performance`). With 5+ videos a term
must appear in 2+ videos; bigrams need 2+ occurrences. Sorted by
`3 x Videos + 2 x InTitle + InTags + 0.1 x min(Count, 50)`.

## 8. Known limits

- The engine scores metadata, not the video itself: it cannot verify that the
  title/thumbnail promise is delivered (YouTube's misleading-metadata policy) -
  `title.relevance` and `tags.relevance` only check consistency with the
  description and tags.
- Thumbnail rules depend on the image metrics produced by `internal/analysis`;
  their thresholds (contrast, sharpness, mobile contrast) are calibrated on
  normalized 0-1 values and may need tuning against real CTR data. Text size,
  face size, subject focus and clutter are calibrated on what top creators
  actually publish (section 9), which is a norm, not proof of higher CTR.
- Text is detected without OCR: word counts are estimates from line sizes,
  and big single glyphs or 3D / gradient lettering can be missed (section 9).
- Studies cited are correlational; niche matters (ALL CAPS helps gaming, hurts
  education; faces help some niches only). Only the title length rule uses the
  creator category (short titles are fine in gaming/entertainment/food).
- Greek stemming is a light suffix stripper, and accent placement is not
  suggested (only words missing a tonos are listed).
- YouTube's Help Center gives 5,000 *characters* for descriptions while the
  Data API counts 5,000 *bytes*; Greek uses 2 bytes per letter, so long Greek
  descriptions get a note when they exceed 5,000 bytes.
- Hashtags: the current Help Center says YouTube ignores all hashtags above 60
  (older guidance said 15). We fail above 15 (over-tagging, risk of removal from
  search) and give 0 points above 60.

## 9. Thumbnail text, faces and the top-creator benchmark

### What the analyzer measures (`internal/analysis`)

- **TextHeight** - letter height of the tallest text line / image height.
  Text is found without OCR (stroke-width glyph candidates chained into
  lines, see `text.go`). The height of a line is its box height, capped at
  1.2x the median glyph height of the line, so a box that merged two stacked
  lines never counts as one giant line. **TextLines** counts rows (lines
  that share most of their vertical extent and have similar heights are one
  row). **TextCenterX/Y** is the area-weighted centroid of the text boxes.
  **FaceCenterX/Y** is the centre of the largest face.
- **Precision filter** (added Oct 2026 after reviewing 600 real thumbnails):
  designed overlay text has a median glyph contrast >= 0.55; weaker lines are
  kept only when they sit on little skin colour (< 35%), show letter strokes,
  have 4+ glyphs (or contrast >= 0.45) and are not much taller than their
  glyphs. This removed the typical false positives of photo-heavy thumbnails
  (eyes and teeth of faces the face detector missed, gold statues, windows,
  people in red clothes, camera lenses).
- **Accuracy** (checked by eye on annotated contact sheets of ~100 thumbnails
  of MrBeast, MKBHD, Mrwhosetheboss, Veritasium, Unboxholics, Akis
  Petretzikis, 2J, PanosDent and GL Show; synthetic tests enforce +-20% of
  the ink height): when the main text is found, the measured line matches
  the main text line (e.g. "DAY 28" 12%, "LIES" 13%, "-$52,000" 20%, the
  small "smartphone" label 6%, Greek titles such as "ΓΑΛΑΚΤΟΜΠΟΥΡΕΚΟ" 11%). Misses: single big glyphs ("3", "A"),
  gradient / 3D / heavily textured lettering ("DUO", "LOS SANTOS"), some
  in-scene posters; in those cases the measured height comes from a smaller
  secondary line or there is no text at all. Analyses stored before these
  fields existed are handled by deriving the height from the text boxes
  (box height / 1.16, the analyzer's padding).

### The benchmark (`internal/benchmark`, embedded in `internal/scoring/benchmark_default.json`)

Built on **2026-10-27** from the 25 newest long-form uploads (Shorts, lives
and videos under 61 s skipped) of each channel, read keyless, thumbnails
analysed with the same analyzer:

- **global_top - "Top creators"** (300 thumbnails): @MrBeast, @MarkRober,
  @mkbhd, @veritasium, @ryan (Ryan Trahan), @ColinandSamir, @aliabdaal,
  @YesTheory, @dudeperfect, @airrack, @StokesTwins, @Mrwhosetheboss.
- **greek_top - "Top Greek creators"** (300 thumbnails): @gl_show,
  @Manos.Official, @2JOfficial, @akis_petretzikis (Άκης Πετρετζίκης),
  @Unboxholics, @2JGamesOfficial, @PanosDentGames, @ItsOnlySkillz,
  @PanosDentOfficial, @MrAntouon, @HackyPixelz, @TechItSerious.

For every metric the benchmark stores p10/p25/p50/p75/p90 plus 21 quantiles
(p0, p5 ... p100) for percentile lookup. Text metrics cover thumbnails with
text only, face size thumbnails with a face only.

| metric | top creators p10 / p25 / p50 / p75 / p90 | top Greek creators p10 / p25 / p50 / p75 / p90 |
|---|---|---|
| uses text | 51% of thumbnails | 62% |
| shows a face | 59% | 76% |
| text height (tallest line / height) | 7.1 / 10.7 / 14.1 / 17.8 / 23.6% | 7.6 / 10.7 / 14.4 / 19.3 / 24.8% |
| text lines | 1 / 1 / 1 / 2 / 2 | 1 / 1 / 1 / 2 / 3 |
| estimated words | 1 / 1 / 2 / 2 / 3 | 1 / 1 / 2 / 3 / 5 |
| largest face (share of frame) | 1.8 / 3.8 / 6.0 / 10.0 / 16.7% | 1.9 / 3.7 / 5.7 / 9.0 / 15.3% |
| contrast (RMS) | 0.20 / 0.23 / 0.25 / 0.28 / 0.30 | 0.22 / 0.24 / 0.26 / 0.29 / 0.32 |
| colourfulness | 41 / 53 / 70 / 85 / 110 | 50 / 63 / 83 / 104 / 119 |
| clutter | 0.40 / 0.53 / 0.66 / 0.76 / 0.86 | 0.53 / 0.63 / 0.75 / 0.87 / 0.94 |
| subject focus | 0.10 / 0.14 / 0.19 / 0.25 / 0.33 | 0.10 / 0.13 / 0.16 / 0.21 / 0.27 |
| contrast at phone size | 0.63 / 0.71 / 0.79 / 0.87 / 0.93 | 0.72 / 0.80 / 0.87 / 0.94 / 0.99 |

Headline: top creators' main text is ~14% of the thumbnail height (letters
~13 px on a 168x94 phone thumbnail), the same for Greek and international
channels; a tenth of their text-bearing thumbnails go below ~7%.

**How the rules use it.** Thresholds are read from the active benchmark at
scoring time and clamped to safe ranges (a rebuilt benchmark can move them a
little, never break them): `thumbnail.text_size` (fail below the smaller p10
of the two groups, clamp 6-7.5%; pass from p25, clamp 9-12%; full points from
p50, clamp 12-16%), `thumbnail.face_size` (fail < p10, clamp 1.2-2.5%; pass
>= p25, clamp 3-5%; full >= p50, clamp 5-9%), `thumbnail.focus` (subject
focus pass from p50, warn from p25), `thumbnail.clutter` (international
group: full points to p50, pass to p75, warn to p90). Contrast and
colourfulness bands were checked against the benchmark and left unchanged
(their pass thresholds 0.22 and 40 sit near or below the top creators' p10-p20). With
the embedded benchmark the top creators' own thumbnails score p10 7.5 /
median 9.0 / p90 9.7 on the thumbnail element; `thumbnail.text_size` fails
7% of their text-bearing thumbnails and `thumbnail.face_size` 8% of those
with a face. `thumbnail.benchmark` (0 points) reports the percentiles of
text size, face size, contrast, colourfulness and clutter.

**API.** `GET /api/videos/{id}/benchmark` returns, per metric, the video's
value, its percentile in each group, the group's p10/p25/p50/p75/p90 and a
verdict (good / typical / weak / poor / unusual). `POST
/api/benchmark/rebuild` (admin) rebuilds it as a background job from
`{"groups":[{"id":"greek_top","label":"...","channels":["@..."]}],
"perChannel":25,"merge":true}` (empty body = the default lists), stores it
in the settings table (`thumb_benchmark`) and applies it at once; stored
scores change on the next audit or re-score. `benchmark.LoadStored` applies a
stored benchmark at startup. To refresh the embedded default run
`KLEOS_BENCH_OUT=internal/scoring/benchmark_default.json go test
./internal/benchmark -run TestBuildLive -v` (network; `KLEOS_BENCH_DEBUG=dir`
also writes annotated contact sheets).

## 10. Rules

### Title - rule weights sum to 103 points

**`title.length` - Title length** (18 pts, high impact) [S1](#s1) [S2](#s2) [S3](#s3)
- Pass: 30-60 characters (full points); 61-70 still fine; 20-29 ok for gaming/entertainment/food; 71-90 warn; 91-100 fail; >100 impossible. Shorts: 15-60.
- Why: Titles are truncated in feeds and search (roughly 60-70 characters on mobile). A 2026 study of 18,080 channels found 30-50 characters the best-performing band and 90+ characters consistently weaker; YouTube's hard limit is 100.
- Fix: Rewrite the title to 30-60 characters with the key words first.

**`title.keyword_front` - Main keyword front-loaded** (14 pts, high impact) [S2](#s2) [S1](#s1) [S4](#s4) [S5](#s5)
- Pass: The main keyword (the title phrase that is also in tags / description / channel topics; accent- and Greeklish-insensitive) starts in the first 40% of the title.
- Why: YouTube advises putting the most important words near the beginning because viewers may see only part of the title. Keyword position in the first 40% of the title correlated with better search performance; an exact keyword in the title gives a slight ranking edge.
- Fix: Start the title with the main search phrase of the video.

**`title.relevance` - Title matches description and tags** (10 pts, medium impact) [S5](#s5) [S6](#s6)
- Pass: >= 50% of the title's content words also appear in the description or tags.
- Why: YouTube recommends picking 1-2 main words and featuring them in both title and description; titles that promise something the video and metadata do not support risk the misleading-metadata / clickbait policy.
- Fix: Mention the title's key words in the first lines of the description and in the tags.

**`title.caps` - ALL CAPS use** (10 pts, medium impact) [S2](#s2) [S1](#s1) [S7](#s7)
- Pass: At most one third of the words (of 4+ letters) in capitals; a fully capitalised title fails.
- Why: YouTube's own guidance: limit ALL CAPS and use it to emphasise one element. Data shows caps help in gaming/entertainment but hurt credibility in education. Acronyms (GTA, ΠΑΟΚ, 4K) are ignored; Greek words in capitals are correctly written without accents.
- Fix: Write the title in sentence case and keep capitals for one emphasised word.

**`title.hook` - Curiosity / value hook** (9 pts, medium impact) [S1](#s1) [S2](#s2) [S8](#s8)
- Pass: Contains at least one of: curiosity/emotional/power word (Greek or English list), a specific number, brackets, or a question.
- Why: Curiosity language was the only title pattern positive across all niches and channel sizes; brackets give a modest lift and specific numbers help in tech, business, fitness and food.
- Fix: Add a hook: a specific number, a bracket like [Οδηγός], or a curiosity phrase.

**`title.duplicate` - Unique vs. other channel titles** (8 pts, medium impact) [S5](#s5) [S2](#s2)
- Pass: Token Jaccard similarity with every other title of the channel < 0.6 (series titles that differ only by number get a warning).
- Why: Near-identical titles compete with each other in search and suggested, and make it hard for viewers to tell videos apart.
- Fix: Give each video a distinct angle in the title, not only a new episode number.

**`title.accents` - Greek accents (τόνοι)** (7 pts, medium impact) [S7](#s7)
- Pass: No lower-case multi-syllable Greek word without a tonos (synizesis words such as ποιος, μια, για are exempt).
- Why: Lower-case Greek words of two or more syllables need a tonos; missing accents look careless to Greek viewers. Words in ALL CAPS are correctly accentless and are not flagged.
- Fix: Add the missing accents (τόνους) to the Greek words in the title.

**`title.punctuation` - Punctuation spam** (6 pts, low impact) [S2](#s2) [S6](#s6)
- Pass: No run of 2+ exclamation/question marks and at most 2 exclamation marks in total.
- Why: Repeated !!! or ??? reads as clickbait and wastes visible characters.
- Fix: Use a single ! or ? at most.

**`title.emoji` - Emoji count** (6 pts, low impact) [S2](#s2)
- Pass: 0-2 emoji.
- Why: YouTube advises limiting emoji and using them only to emphasise emotion; each emoji also costs visible title space.
- Fix: Keep at most 1-2 emoji in the title.

**`title.word_count` - Word count** (5 pts, low impact) [S1](#s1) [S2](#s2)
- Pass: 4-12 words (Shorts: 2-12).
- Why: Very short titles carry too little search context; very long ones are truncated and hard to scan.
- Fix: Aim for 4-12 words.

**`title.hashtags` - Hashtags in title** (5 pts, low impact) [S9](#s9)
- Pass: At most 1 hashtag in the title (Shorts: 2).
- Why: Hashtags in the title become links and take precious visible characters; they belong in the description (YouTube shows up to 3 above the title).
- Fix: Move the hashtags from the title to the end of the description.

**`title.script` - Greek script for Greek channels** (5 pts, low impact) [S10](#s10) [S11](#s11)
- Pass: Greek channel titles are written in Greek script (Greeklish-only titles warn; English titles are noted).
- Why: Greeks search in both Greek and Greeklish, and engines treat Greeklish as a different language. A Greek-script title reads natively; the Greeklish spellings can go into tags.
- Fix: Write the title in Greek script and put the Greeklish spelling in the tags.


### Description - rule weights sum to 85 points

**`description.length` - Description length** (14 pts, high impact) [S5](#s5) [S3](#s3) [S12](#s12)
- Pass: >= 250 words full points, 150+ pass; 80-149 warn; < 80 weak; over 5,000 characters is rejected. Shorts: >= 20 words.
- Why: Descriptions tell the algorithm and viewers what the video is about and are matched against search terms; a thin description gives YouTube little text to understand the video.
- Fix: Write at least 150-250 words that describe what the viewer will learn or see.

**`description.hook` - First lines (above the fold)** (15 pts, high impact) [S5](#s5) [S13](#s13)
- Pass: The first ~150 characters are a sentence about this video (not a link or a repeated template line) and contain the main keyword.
- Why: Only the first lines show before 'more' and in search; YouTube recommends using them to describe the video. A link or a channel template as the first line wastes that space.
- Fix: Open the description with one or two sentences about this video that include the main keyword.

**`description.keywords` - Main keyword usage** (9 pts, medium impact) [S5](#s5) [S6](#s6) [S4](#s4)
- Pass: Main keyword appears 2-5 times (1 = warn, 0 = fail; 6-7 ok; 8+, or 6+ at > 4% of all words = stuffing).
- Why: Feature 1-2 main words in both title and description; repeating them unnaturally is keyword stuffing, which YouTube's spam policies prohibit.
- Fix: Use the main keyword 2-4 times naturally in the description.

**`description.chapters` - Chapters (timestamps)** (10 pts, medium impact) [S14](#s14) [S5](#s5)
- Pass: Videos >= 4 min have valid chapters. Shorts and short videos are not judged.
- Why: Chapters help viewers navigate longer videos and appear in search. YouTube requires the first timestamp at 00:00, at least 3 timestamps in ascending order and chapters of at least 10 seconds.
- Fix: Add chapters: 00:00 Intro, then at least two more timestamps, each 10+ seconds apart.

**`description.unique` - Unique text vs. template** (10 pts, medium impact) [S5](#s5)
- Pass: >= 50% of the description text is unique to this video (lines repeated in 30%+ of the channel's other descriptions count as template).
- Why: YouTube asks for a unique description per video so it stands out from similar videos; a description that is mostly the channel template adds no information.
- Fix: Write video-specific text above the shared template (socials, gear, links).

**`description.cta` - Call to action** (6 pts, medium impact) [S4](#s4) [S6](#s6)
- Pass: Contains a CTA in Greek or English (εγγραφή, κάνε like, σχολίασε, ακολούθησέ με, subscribe, comment ...).
- Why: Asking viewers to subscribe, like or comment is explicitly allowed and 'subscriptions driven' correlates with rankings.
- Fix: Add one clear CTA, e.g. 'Κάνε εγγραφή για νέο βίντεο κάθε εβδομάδα'.

**`description.stuffing` - No tag dumps / keyword stuffing** (7 pts, medium impact) [S9](#s9) [S6](#s6) [S15](#s15)
- Pass: No comma-separated keyword lists, 'Tags:' blocks or one word repeated in > 5% of the text.
- Why: Adding ordinary descriptive tags or repetitive sentences to the description is prohibited by YouTube's hashtag and spam policies and can lead to removal or penalties.
- Fix: Delete the keyword list; put keywords in the Tags field instead.

**`description.disclosure` - Affiliate disclosure** (5 pts, medium impact) [S6](#s6) [S16](#s16)
- Pass: When affiliate links are present, a disclosure such as 'affiliate link', '#ad', 'χορηγία' or 'διαφήμιση' is present.
- Why: Affiliate or sponsored links should be disclosed so viewers know the creator earns from them (trust, and advertising rules).
- Fix: Add a line such as 'Οι σύνδεσμοι είναι affiliate - με στηρίζεις χωρίς επιπλέον κόστος'.

**`description.hashtags` - Hashtags** (5 pts, low impact) [S9](#s9)
- Pass: 1-3 relevant hashtags (Shorts: up to 5); 4-15 warn; > 15 fail.
- Why: Up to three hashtags are shown above the title; over-tagging makes them less relevant and can remove the video from search, and with more than 60 YouTube ignores every hashtag.
- Fix: Keep 1-3 relevant hashtags at the end of the description.

**`description.structure` - Readable structure** (4 pts, low impact) [S5](#s5)
- Pass: Longer descriptions (> 300 characters) use at least 3 lines / paragraph breaks.
- Why: Paragraphs, bullet lists and line breaks make the description scannable on mobile; YouTube supports bullets and formatting.
- Fix: Split the description into short paragraphs or a bullet list.


### Tags - rule weights sum to 82 points

**`tags.count` - Number of tags** (18 pts, high impact) [S15](#s15) [S4](#s4)
- Pass: 5-15 tags; 3-4 or 16-25 ok-ish; 0 fails.
- Why: Tags play a minimal role in discovery but help with misspellings and variants (very relevant for Greek/Greeklish). A small focused set beats none or a dump.
- Fix: Use 5-15 focused tags.

**`tags.first` - First tag = main keyword** (12 pts, medium impact) [S4](#s4) [S15](#s15)
- Pass: The first tag matches (or contains) the main keyword of the title.
- Why: Including the target keyword as a tag may help slightly; the first tag is commonly the main phrase.
- Fix: Make the main keyword of the title your first tag.

**`tags.relevance` - Relevant tags** (12 pts, medium impact) [S6](#s6) [S15](#s15)
- Pass: >= 70% of tags share a word with the title or description (brand tag counts as relevant).
- Why: Unrelated tags are misleading metadata and dilute relevance.
- Fix: Remove tags that are not about this video.

**`tags.variants` - Greek + Greeklish variants** (10 pts, medium impact) [S15](#s15) [S10](#s10) [S11](#s11)
- Pass: Greek channels: at least one Greek-script tag and one Greeklish tag.
- Why: Tags are useful for spelling variants. Greek viewers search in Greek script and in Greeklish with several competing spellings, and engines treat the two as different languages.
- Fix: Add Greeklish spellings of the main keyword (e.g. 'syntages', 'sintages') next to the Greek tags.

**`tags.length` - Tag field length** (8 pts, medium impact) [S12](#s12)
- Pass: 100-500 characters used (API counting).
- Why: The tags field is limited to 500 characters (commas count, multi-word tags count their quotes); over the limit the save is rejected.
- Fix: Keep the total tag length under 500 characters.

**`tags.mix` - Broad + long-tail mix** (7 pts, low impact) [S15](#s15) [S4](#s4)
- Pass: At least one 1-word tag and one 2-4-word tag.
- Why: A mix of broad (1 word) and specific (2-4 words) tags covers both topic and exact queries.
- Fix: Mix broad one-word tags with 2-4-word phrases.

**`tags.brand` - Channel / brand tag** (6 pts, low impact) [S15](#s15)
- Pass: One tag contains the channel name or handle.
- Why: A channel-name tag helps people searching for the creator and ties videos together.
- Fix: Add the channel name as a tag.

**`tags.duplicates` - No duplicate tags** (5 pts, low impact) [S12](#s12)
- Pass: No duplicates after removing accents and case.
- Why: Tags that differ only in accents or case waste the 500-character budget (search is accent-insensitive).
- Fix: Remove tags that differ only by accents or capital letters.

**`tags.long` - Tag shape** (4 pts, low impact) [S15](#s15)
- Pass: Every tag <= 30 characters, <= 5 words, without '#'.
- Why: Tags longer than ~30 characters or 5 words rarely match real queries; '#' in tags is meaningless.
- Fix: Shorten long tags to the phrase people actually search.


### Thumbnail - rule weights sum to 144 points

**`thumbnail.custom` - Custom thumbnail** (18 pts, high impact) [S2](#s2) [S17](#s17) [S8](#s8)
- Pass: A custom (designed) thumbnail is used. Shorts are not judged.
- Why: YouTube: 90% of the best-performing videos have custom thumbnails.
- Fix: Upload a designed custom thumbnail instead of a frame grab.

**`thumbnail.contrast` - Contrast** (11 pts, high impact) [S18](#s18) [S2](#s2)
- Pass: RMS luma contrast >= 0.22 (0.16-0.22 warn, < 0.10 fail).
- Why: High contrast was present in over half of 500 breakout thumbnails; flat images disappear in the feed.
- Fix: Increase contrast: bright subject on a darker background, add an outline.

**`thumbnail.mobile` - Mobile legibility** (11 pts, high impact) [S18](#s18) [S17](#s17)
- Pass: Contrast after downscaling to 168x94 >= 0.20 (0.13-0.20 warn).
- Why: Most views come from phones where a thumbnail is about 168x94 px; it must still read at that size.
- Fix: Check the thumbnail at phone size: bigger subject, fewer elements, stronger contrast.

**`thumbnail.focus` - Clear focal point** (11 pts, high impact) [S18](#s18) [S19](#s19) [S2](#s2)
- Pass: A visible face (>= the top creators' p25 face size, ~3.7% of the frame) or a salient subject at least as concentrated as the top creators' median (focus >= ~0.2; 0.5 without a benchmark). Below their p25 focus (~0.13) with no face is a weak warning.
- Why: Good thumbnails deliver one idea with one clear subject. Faces appear in ~69% of breakout thumbnails, but large datasets show faces are not universally better, so a clear subject (face or object) is what we reward.
- Fix: Build the thumbnail around one large subject (a face or the key object).

**`thumbnail.colorfulness` - Colorfulness** (9 pts, medium impact) [S20](#s20) [S2](#s2) [S18](#s18)
- Pass: M >= 40 good, >= 60 strong; 25-40 warn; < 15 fail.
- Why: Dynamic colour helps catch the eye (YouTube), measured with the Hasler-Suesstrunk colourfulness metric (perceptual scale from 'not' to 'extremely' colourful).
- Fix: Use bolder, complementary colours.

**`thumbnail.text` - Text amount** (9 pts, medium impact) [S18](#s18) [S2](#s2)
- Pass: Text covers 2-25% of the image (no text = mild warning, > 40% fail).
- Why: Breakout thumbnails use short overlay text (median 5 words, 3-5 recommended) in a large font; text-heavy thumbnails are unreadable on phones.
- Fix: Use 2-4 big words, not sentences.

**`thumbnail.resolution` - Resolution & aspect** (7 pts, medium impact) [S17](#s17)
- Pass: >= 1280 px wide (HD/maxres available) and 16:9. Shorts: >= 640 px on the short side, any vertical ratio.
- Why: YouTube recommends the largest possible 16:9 image (min width 640 px; 1280x720 or more for HD).
- Fix: Export the thumbnail at 1280x720 or larger, 16:9.

**`thumbnail.brightness` - Brightness** (7 pts, medium impact) [S18](#s18)
- Pass: Mean luma 0.35-0.70 (0.25-0.80 warn).
- Why: Very dark thumbnails vanish in dark mode and small sizes; over-bright ones look washed out.
- Fix: Brighten the subject (or darken a washed-out background).

**`thumbnail.clutter` - Clutter** (7 pts, medium impact) [S2](#s2) [S18](#s18)
- Pass: Calibrated on the international top creators of the benchmark (whose thumbnails are detailed renders): full points up to their median (~0.66), pass up to their p75 (~0.76), warn up to their p90 (~0.86), fail above. Without a benchmark: <= 0.45 pass, 0.45-0.65 warn.
- Why: YouTube warns not to make the design too complex; a busy image reads as noise in a fraction of a second.
- Fix: Remove background clutter and secondary elements.

**`thumbnail.sharpness` - Sharpness** (6 pts, medium impact) [S17](#s17)
- Pass: Normalized Laplacian variance >= 0.35 (0.15-0.35 warn).
- Why: Blurry frame grabs look low-effort; YouTube asks for the largest possible image.
- Fix: Use a sharp, high-resolution source image.

**`thumbnail.duplicate` - Not a near-duplicate** (6 pts, medium impact) [S2](#s2)
- Pass: dHash Hamming distance to every other channel thumbnail > 10 bits (<= 5 fail).
- Why: Re-using almost the same thumbnail makes new videos look like old ones in the feed.
- Fix: Design a visibly different thumbnail for each video.

**`thumbnail.consistency` - Channel branding** (5 pts, low impact) [S2](#s2)
- Pass: Shares at least one accent colour with the channel's recurring palette (needs 4+ analysed thumbnails).
- Why: YouTube suggests overlaying images with your branding; a recognisable palette helps subscribers spot your videos.
- Fix: Reuse your brand accent colour or frame style.

**`thumbnail.saturation` - Saturation** (4 pts, low impact) [S18](#s18)
- Pass: Mean HSV saturation 0.20-0.80.
- Why: Washed-out or neon-oversaturated images both look unprofessional.
- Fix: Adjust saturation: more vivid if dull, calmer if neon.

**`thumbnail.text_position` - Text clear of the time stamp** (3 pts, low impact) [S18](#s18)
- Pass: No text box in the lower-right corner.
- Why: YouTube overlays the duration in the lower-right corner; text there gets covered.
- Fix: Move the text away from the lower-right corner.

**`thumbnail.text_size` - Text readable on a phone** (10 pts, high impact) [S18](#s18) [S21](#s21) [S22](#s22) [S23](#s23) [S24](#s24) [S25](#s25) [S26](#s26)
- Pass: Tallest text line >= the top creators' p25 (~10.5% of the height, letters ~10 px at 168x94); full points from their median (~14%). Below their p10 (~7%, < 7 px letters) fails. A single tiny line at the frame edge (logo, price tag) only warns. Frame grabs and Shorts are not judged.
- Why: Most watch time is on phones, where a thumbnail can be as small as 168x94 px; text that cannot be read at that size does not exist. A line of h% of the thumbnail height is ~0.94*h px tall there, while phone UIs never go below 11-12 pt text. Top creators' main text is big: in our benchmark of 600 thumbnails of 24 top channels (Oct 2026) the tallest text line has a median of ~14% of the height (p25 ~11%, p10 ~7%), for international and Greek creators alike.
- Fix: Make the main 2-4 words at least ~15% of the thumbnail height; remove secondary small text.

**`thumbnail.text_amount` - Text lines & words** (5 pts, medium impact) [S21](#s21) [S18](#s18) [S27](#s27)
- Pass: <= 3 text lines and < 7 estimated words (3 lines need a big main line). 4 lines or 7-10 words warn, 5+ lines or 11+ words fail (top creators: median 1-2 lines and 2 words, p90 2-3 lines and 3-5 words). Words are estimated from the size of the text lines (no OCR).
- Why: Thumbnail text must be read in a split second: Paddy Galloway limits it to 1-4 words, vidIQ found a median of 5 words and that past six words text gets hard to read on mobile, and 1of10 found the best setups use no text or fewer than 10 characters. Top creators use one line (median), at most two or three.
- Fix: Keep one headline of 2-4 big words; drop the extra lines.

**`thumbnail.face_size` - Face size** (7 pts, medium impact) [S18](#s18) [S19](#s19) [S21](#s21)
- Pass: Largest face >= the top creators' p25 (~3.7% of the frame, a quarter of the height); full points from their median (~6%). Below their p10 (~1.8%) fails. No face = not judged (faces are not required).
- Why: An expression only reads on a phone when the face is big: vidIQ advises a face filling roughly a quarter to a third of the frame. In our top-creator benchmark the largest face (detector box, forehead to chin) has a median of ~6% of the frame area (~33% of the height), p25 ~3.7%, p10 ~1.8%.
- Fix: Crop closer: make one expressive face at least a quarter to a third of the thumbnail height.

**`thumbnail.face_position` - Face placement** (4 pts, low impact) [S2](#s2) [S28](#s28) [S18](#s18)
- Pass: The largest face is not cut by the side or bottom of the frame, does not overlap the duration-stamp corner (lower-right 22% x 20%) and its centre is not pushed against the side (< 12% / > 88%) or low (> 72% of the height). Centred or on a third line both pass.
- Why: YouTube suggests the rule of thirds; the lower-right corner is covered by the duration stamp and the bottom edge by the progress bar, and a face cut by the frame side loses the expression.
- Fix: Place the face on a third line, fully inside the frame and away from the lower-right corner.

**`thumbnail.text_consistency` - Text style matches the channel** (4 pts, low impact) [S18](#s18) [S22](#s22) [S2](#s2)
- Pass: Compared with the channel's other thumbnails with text (4+ needed): the tallest line is within 1.8x of the channel median and, when the channel has a fixed text position (median spread <= 0.25), the text centre is within 0.3 of it. A thumbnail without text warns when 75%+ of the channel's thumbnails carry text.
- Why: A consistent colour scheme, font, layout and text placement turns thumbnails into a brand that subscribers spot in the feed.
- Fix: Use the channel's usual headline size and position.

**`thumbnail.benchmark` - Compared with top creators** (0 pts, low impact) [S18](#s18)
- Pass: Informational: percentiles of text size, face size, contrast, colourfulness and clutter.
- Why: Where this thumbnail sits in the distributions of the top-creator benchmark (international and Greek groups, 600 thumbnails of 24 channels, newest long-form uploads, Oct 2026). Information only.
- Fix: Open the benchmark panel to see which measurements fall below top creators.


### Links - rule weights sum to 81 points

**`links.socials_present` - Socials present** (20 pts, high impact) [S5](#s5) [S29](#s29)
- Pass: >= 80% of the creator's canonical socials are linked (without a configured profile: 2+ social links). Not judged for Shorts (links are not clickable there).
- Why: Every description is a landing page; the creator's official socials should be one tap away (YouTube recommends linking playlists, collaborators and profile links).
- Fix: Add the socials block with all official accounts.

**`links.wrong_account` - Links point to the right accounts** (16 pts, high impact) [S16](#s16)
- Pass: Every social link of a platform in the profile points to the canonical account (guest credits next to the canonical link are allowed).
- Why: Old or wrong handles send fans to dead or someone else's profiles.
- Fix: Replace outdated social links with the official ones (use Fix links).

**`links.broken` - No broken links** (16 pts, high impact) [S16](#s16)
- Pass: No link returns HTTP >= 400 or a network error.
- Why: Broken links waste clicks and look abandoned. 403/429 from bot-protected social sites are reported as unverifiable, not broken.
- Fix: Remove or update the broken links.

**`links.above_fold` - Key link above the fold** (8 pts, medium impact) [S5](#s5)
- Pass: When the description has links, one appears within the first 3 lines.
- Why: Only the first lines are visible before 'more'; if the video promotes a link it should be visible without expanding.
- Fix: Put the most important link in line 2 or 3 of the description.

**`links.consistency` - Consistent socials block** (6 pts, low impact) [S5](#s5)
- Pass: Contains every social platform that 60%+ of the channel's other descriptions link.
- Why: Viewers learn where to find the socials; a block that changes from video to video looks unmaintained.
- Fix: Use the same socials block in every description (YouTube default description).

**`links.shorteners` - Transparent links** (5 pts, low impact) [S16](#s16)
- Pass: No bit.ly / tinyurl-style shortened links.
- Why: Generic shorteners hide the destination, which reduces trust; YouTube's policies cover obfuscated links too.
- Fix: Use the full destination URL (or a branded domain).

**`links.linktree` - Direct links, not only link-in-bio** (5 pts, low impact) [S5](#s5)
- Pass: A Linktree-style link is accompanied by direct links to the main platforms.
- Why: A link-in-bio page adds an extra tap before the destination; YouTube descriptions have room for direct links.
- Fix: Add direct links to your top 2-3 platforms next to the Linktree.

**`links.email` - Business e-mail** (5 pts, low impact) [S13](#s13)
- Pass: A business e-mail is in the description (or at least on the channel).
- Why: Brands look for a contact e-mail in the description or About section.
- Fix: Add a business e-mail, e.g. 'Συνεργασίες: name@domain.gr'.


### Channel (ScoreChannel only) - rule weights sum to 88 points

**`channel.cadence` - Upload cadence** (15 pts, high impact) [S30](#s30)
- Pass: >= 1 upload/week and last upload within 30 days (2-4/month ok; > 90 days inactive fails).
- Why: YouTube calls a consistent, sustainable release schedule critical for building audience expectations.
- Fix: Publish on a regular schedule (at least weekly).

**`channel.about_length` - Channel description** (12 pts, medium impact) [S13](#s13)
- Pass: >= 100 words (50-99 warn, empty fails).
- Why: The channel description converts visitors to subscribers and helps channel search; the first 100-150 characters show in search.
- Fix: Write a 100-200 word channel description: who it is for, what, how often.

**`channel.links` - Channel profile links** (10 pts, medium impact) [S29](#s29) [S5](#s5)
- Pass: >= 3 links in the channel's About/links section.
- Why: Profile links sit next to the Subscribe button and are the only clickable links for Shorts viewers.
- Fix: Add your main socials and website as channel profile links.

**`channel.email` - Contact e-mail** (8 pts, medium impact) [S13](#s13)
- Pass: A business e-mail is public on the channel.
- Why: A public business e-mail makes sponsorship deals possible.
- Fix: Add a business e-mail to the channel's About section.

**`channel.about_keywords` - Keywords in channel description** (8 pts, medium impact) [S13](#s13)
- Pass: One of the channel's top topics appears in the first 150 characters.
- Why: Keywords in the channel description help channel SEO; the opening sentence should state the positioning.
- Fix: Mention your main topic in the first sentence of the channel description.

**`channel.keywords` - Channel keywords** (6 pts, low impact) [S15](#s15)
- Pass: >= 5 channel keywords (Greek and Greeklish).
- Why: Channel keywords (YouTube Studio > Settings) describe the channel's topics.
- Fix: Add 5-15 channel keywords in YouTube Studio settings.

**`channel.handle` - Handle** (5 pts, low impact) [S5](#s5)
- Pass: The channel has a @handle.
- Why: A @handle makes the channel easy to mention and find.
- Fix: Claim a short @handle that matches your name on other platforms.

**`channel.template` - Description template** (6 pts, low impact) [S5](#s5)
- Pass: The most common description block appears in >= 80% of videos.
- Why: A default description (socials, links) applied to every upload keeps information consistent.
- Fix: Set a default description template in YouTube Studio upload defaults.

**`channel.thumb_style` - Thumbnail style consistency** (6 pts, low impact) [S2](#s2)
- Pass: A recurring accent colour appears in >= 40% of analysed thumbnails.
- Why: Branding overlays and a recurring palette make thumbnails recognisable to subscribers.
- Fix: Pick 1-2 brand colours and use them in every thumbnail.

**`channel.thumb_text_style` - Thumbnail text style** (6 pts, medium impact) [S18](#s18) [S22](#s22) [S21](#s21)
- Pass: With 4+ analysed thumbnails: the channel's median tallest text line is at least the top creators' p10 (~7% of the height); text is used consistently (in >= 70% or <= 30% of thumbnails); and among thumbnails with text the size spread (IQR / median) is <= 0.6 and the position spread <= 0.25.
- Why: A recognisable text style (same size and place, used consistently or not at all) helps subscribers spot new videos, and text that is typically too small fails on every upload at once.
- Fix: Pick one headline style: 2-4 big words (~15% of the height) in the same place on every thumbnail.

**`channel.language` - Language consistency** (6 pts, low impact) [S10](#s10)
- Pass: >= 80% of titles in the channel's main language.
- Why: Mixing languages confuses viewers and recommendations about who the channel is for.
- Fix: Keep titles in one language (use YouTube's translations for others).


## Sources

All sources were opened and read in October 2026.

1. <a id="s1"></a>[AIR Media-Tech - Title study of 18,080 channels in 11 niches (2026): 30-50 chars best, 90+ underperform, keyword in first 40%](https://air.io/en/audience-growth/how-to-write-a-youtube-title-that-gets-clicked-research-across-11-niches)
2. <a id="s2"></a>[YouTube Help - Thumbnail & title tips (front-load, limit ALL CAPS and emoji, 90% of top videos use custom thumbnails)](https://support.google.com/youtube/answer/12340300)
3. <a id="s3"></a>[YouTube Help - Edit video settings (title max 100 chars, description max 5,000 chars, tags play a minimal role)](https://support.google.com/youtube/answer/57404)
4. <a id="s4"></a>[Backlinko - We analyzed 1.3M YouTube videos (keyword in title slight edge, tags weak, keyword-optimized descriptions ~no correlation)](https://backlinko.com/youtube-ranking-factors)
5. <a id="s5"></a>[YouTube Help - Tips for video descriptions (first lines, unique text, 1-2 main keywords in title and description, chapters)](https://support.google.com/youtube/answer/12948449)
6. <a id="s6"></a>[YouTube Help - Spam policy (malicious clickbait, misleading titles/thumbnails/descriptions)](https://support.google.com/youtube/answer/2801973)
7. <a id="s7"></a>[xgreek (CTAN) - Greek upper case loses accents, keeps dialytika](https://tug.ctan.org/macros/unicodetex/latex/xgreek/xgreek.pdf)
8. <a id="s8"></a>[YouTube Help - A/B test titles & thumbnails (winner by watch time share)](https://support.google.com/youtube/answer/16391400)
9. <a id="s9"></a>[YouTube Help - Hashtags (3 shown above the title, over-tagging, >60 hashtags ignored)](https://support.google.com/youtube/answer/6390658)
10. <a id="s10"></a>[Lazarinis et al. (2007) - Querying the Greek web in Greeklish (engines treat Greeklish as a different language)](https://docslib.org/doc/5249214/querying-the-greek-web-in-greeklish)
11. <a id="s11"></a>[Androutsopoulos (2009) - 'Greeklish': transliteration practice (phonetic vs orthographic schemes)](https://eclass-b.uoa.gr/modules/document/file.php/MEDIA139/%CE%91%CE%BD%CE%B1%CE%B3%CE%BD%CF%8E%CF%83%CE%BC%CE%B1%CF%84%CE%B1/Androutsopoulos%2C%20Greeklish%20%282009%29.pdf)
12. <a id="s12"></a>[YouTube Data API - Videos resource (title 100 chars, description 5,000 bytes, tags 500 chars incl. commas and quotes)](https://developers.google.com/youtube/v3/docs/videos)
13. <a id="s13"></a>[Backlinko - YouTube channel description (first 100-150 characters shown in search)](https://backlinko.com/hub/youtube/channel-description)
14. <a id="s14"></a>[YouTube Help - Video chapters (00:00 first, at least 3, ascending, min 10 s)](https://support.google.com/youtube/answer/9884579)
15. <a id="s15"></a>[YouTube Help - Add tags (useful for misspellings, otherwise a minimal role)](https://support.google.com/youtube/answer/146402)
16. <a id="s16"></a>[YouTube Help - External links policy](https://support.google.com/youtube/answer/9054257)
17. <a id="s17"></a>[YouTube Help - Add custom thumbnails (16:9, min width 640 px, 2 MB mobile / 50 MB desktop)](https://support.google.com/youtube/answer/72431)
18. <a id="s18"></a>[vidIQ - Thumbnail design tips, study of 500 breakout videos (2026): faces 69%, high contrast, 3-5 words, avoid lower-right](https://vidiq.com/blog/post/youtube-thumbnail-design-tips/)
19. <a id="s19"></a>[Search Engine Journal - Do faces help YouTube thumbnails? (1of10 300k-video data; YouTube tests by watch time), Dec 2025](https://www.searchenginejournal.com/do-faces-help-youtube-thumbnails-heres-what-the-data-says/563944/)
20. <a id="s20"></a>[PyImageSearch - Image colorfulness (Hasler & Suesstrunk 2003 metric)](https://pyimagesearch.com/2017/06/05/computing-image-colorfulness-with-opencv-and-python/)
21. <a id="s21"></a>[Paddy Galloway - thumbnail thread: limit text to 1-4 words readable in a split second, 1-2 faces, 3 or fewer major elements (Oct 2021)](https://x.com/PaddyG96/status/1450463472907657220)
22. <a id="s22"></a>[Thumbnail Test - Best practices: text brief and large enough to read when the thumbnail is small; consistent colours, fonts and layout](https://thumbnailtest.com/guides/best-practices-youtube-thumbnail/)
23. <a id="s23"></a>[imgcruncher - Thumbnail size guide 2026: suggested sidebar ~168 CSS px wide, whatever cannot be read at that size does not exist](https://imgcruncher.com/blog/youtube-thumbnail-size-2026)
24. <a id="s24"></a>[Apple Human Interface Guidelines - Typography: iOS minimum text size 11 pt](https://developer.apple.com/design/human-interface-guidelines/typography)
25. <a id="s25"></a>[Material Components - Typography: smallest body text 12sp, labels 11sp](https://github.com/material-components/material-components-android/blob/master/docs/theming/Typography.md)
26. <a id="s26"></a>[YouTube press page (2019): more than 70% of YouTube watch time comes from mobile devices](https://web.archive.org/web/20190903194513/https://www.youtube.com/about/press/)
27. <a id="s27"></a>[1of10 - What makes a video go viral in 2025: best setups have no text or < 10 characters covering < 7% of the image](https://1of10.com/blog/what-actually-makes-a-youtube-video-go-viral-in-2025/)
28. <a id="s28"></a>[ThumbnailPeak - Thumbnail safe zone: keep the bottom-right 350x200 of 1280x720 clear (duration stamp), progress bar along the bottom](https://thumbnailpeak.com/blog/youtube-thumbnail-safe-zone)
29. <a id="s29"></a>[TechCrunch - Links in Shorts descriptions no longer clickable (Aug 31, 2023)](https://techcrunch.com/2023/08/10/youtube-is-disabling-links-on-shorts-to-cut-down-on-spam/)
30. <a id="s30"></a>[YouTube Help - Upload schedule tips (consistent, sustainable schedule)](https://support.google.com/youtube/answer/13616979)
