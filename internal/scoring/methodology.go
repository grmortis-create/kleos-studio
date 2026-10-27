package scoring

import "kleos/internal/model"

// Research sources (all opened and read while building the rules, Oct 2026).
var (
	srcEditSettings = model.Source{Title: "YouTube Help - Edit video settings (title max 100 chars, description max 5,000 chars, tags play a minimal role)", URL: "https://support.google.com/youtube/answer/57404"}
	srcAPIVideos    = model.Source{Title: "YouTube Data API - Videos resource (title 100 chars, description 5,000 bytes, tags 500 chars incl. commas and quotes)", URL: "https://developers.google.com/youtube/v3/docs/videos"}
	srcTitleTips    = model.Source{Title: "YouTube Help - Thumbnail & title tips (front-load, limit ALL CAPS and emoji, 90% of top videos use custom thumbnails)", URL: "https://support.google.com/youtube/answer/12340300"}
	srcDescTips     = model.Source{Title: "YouTube Help - Tips for video descriptions (first lines, unique text, 1-2 main keywords in title and description, chapters)", URL: "https://support.google.com/youtube/answer/12948449"}
	srcHashtags     = model.Source{Title: "YouTube Help - Hashtags (3 shown above the title, over-tagging, >60 hashtags ignored)", URL: "https://support.google.com/youtube/answer/6390658"}
	srcChapters     = model.Source{Title: "YouTube Help - Video chapters (00:00 first, at least 3, ascending, min 10 s)", URL: "https://support.google.com/youtube/answer/9884579"}
	srcTags         = model.Source{Title: "YouTube Help - Add tags (useful for misspellings, otherwise a minimal role)", URL: "https://support.google.com/youtube/answer/146402"}
	srcThumbSpecs   = model.Source{Title: "YouTube Help - Add custom thumbnails (16:9, min width 640 px, 2 MB mobile / 50 MB desktop)", URL: "https://support.google.com/youtube/answer/72431"}
	srcABTest       = model.Source{Title: "YouTube Help - A/B test titles & thumbnails (winner by watch time share)", URL: "https://support.google.com/youtube/answer/16391400"}
	srcSpam         = model.Source{Title: "YouTube Help - Spam policy (malicious clickbait, misleading titles/thumbnails/descriptions)", URL: "https://support.google.com/youtube/answer/2801973"}
	srcExtLinks     = model.Source{Title: "YouTube Help - External links policy", URL: "https://support.google.com/youtube/answer/9054257"}
	srcUpload       = model.Source{Title: "YouTube Help - Upload schedule tips (consistent, sustainable schedule)", URL: "https://support.google.com/youtube/answer/13616979"}
	srcBacklinko    = model.Source{Title: "Backlinko - We analyzed 1.3M YouTube videos (keyword in title slight edge, tags weak, keyword-optimized descriptions ~no correlation)", URL: "https://backlinko.com/youtube-ranking-factors"}
	srcBLChannel    = model.Source{Title: "Backlinko - YouTube channel description (first 100-150 characters shown in search)", URL: "https://backlinko.com/hub/youtube/channel-description"}
	srcAIR          = model.Source{Title: "AIR Media-Tech - Title study of 18,080 channels in 11 niches (2026): 30-50 chars best, 90+ underperform, keyword in first 40%", URL: "https://air.io/en/audience-growth/how-to-write-a-youtube-title-that-gets-clicked-research-across-11-niches"}
	srcSEJFaces     = model.Source{Title: "Search Engine Journal - Do faces help YouTube thumbnails? (1of10 300k-video data; YouTube tests by watch time), Dec 2025", URL: "https://www.searchenginejournal.com/do-faces-help-youtube-thumbnails-heres-what-the-data-says/563944/"}
	srcVidIQThumbs  = model.Source{Title: "vidIQ - Thumbnail design tips, study of 500 breakout videos (2026): faces 69%, high contrast, 3-5 words, avoid lower-right", URL: "https://vidiq.com/blog/post/youtube-thumbnail-design-tips/"}
	srcShortsLinks  = model.Source{Title: "TechCrunch - Links in Shorts descriptions no longer clickable (Aug 31, 2023)", URL: "https://techcrunch.com/2023/08/10/youtube-is-disabling-links-on-shorts-to-cut-down-on-spam/"}
	srcGreeklish    = model.Source{Title: "Androutsopoulos (2009) - 'Greeklish': transliteration practice (phonetic vs orthographic schemes)", URL: "https://eclass-b.uoa.gr/modules/document/file.php/MEDIA139/%CE%91%CE%BD%CE%B1%CE%B3%CE%BD%CF%8E%CF%83%CE%BC%CE%B1%CF%84%CE%B1/Androutsopoulos%2C%20Greeklish%20%282009%29.pdf"}
	srcGreekSearch  = model.Source{Title: "Lazarinis et al. (2007) - Querying the Greek web in Greeklish (engines treat Greeklish as a different language)", URL: "https://docslib.org/doc/5249214/querying-the-greek-web-in-greeklish"}
	srcGreekCaps    = model.Source{Title: "xgreek (CTAN) - Greek upper case loses accents, keeps dialytika", URL: "https://tug.ctan.org/macros/unicodetex/latex/xgreek/xgreek.pdf"}
	srcPaddyText    = model.Source{Title: "Paddy Galloway - thumbnail thread: limit text to 1-4 words readable in a split second, 1-2 faces, 3 or fewer major elements (Oct 2021)", URL: "https://x.com/PaddyG96/status/1450463472907657220"}
	src1of10Viral   = model.Source{Title: "1of10 - What makes a video go viral in 2025: best setups have no text or < 10 characters covering < 7% of the image", URL: "https://1of10.com/blog/what-actually-makes-a-youtube-video-go-viral-in-2025/"}
	srcThumbTest    = model.Source{Title: "Thumbnail Test - Best practices: text brief and large enough to read when the thumbnail is small; consistent colours, fonts and layout", URL: "https://thumbnailtest.com/guides/best-practices-youtube-thumbnail/"}
	srcThumbSafe    = model.Source{Title: "ThumbnailPeak - Thumbnail safe zone: keep the bottom-right 350x200 of 1280x720 clear (duration stamp), progress bar along the bottom", URL: "https://thumbnailpeak.com/blog/youtube-thumbnail-safe-zone"}
	srcThumbSize    = model.Source{Title: "imgcruncher - Thumbnail size guide 2026: suggested sidebar ~168 CSS px wide, whatever cannot be read at that size does not exist", URL: "https://imgcruncher.com/blog/youtube-thumbnail-size-2026"}
	srcAppleType    = model.Source{Title: "Apple Human Interface Guidelines - Typography: iOS minimum text size 11 pt", URL: "https://developer.apple.com/design/human-interface-guidelines/typography"}
	srcMaterialType = model.Source{Title: "Material Components - Typography: smallest body text 12sp, labels 11sp", URL: "https://github.com/material-components/material-components-android/blob/master/docs/theming/Typography.md"}
	srcYTMobile     = model.Source{Title: "YouTube press page (2019): more than 70% of YouTube watch time comes from mobile devices", URL: "https://web.archive.org/web/20190903194513/https://www.youtube.com/about/press/"}
	srcHasler       = model.Source{Title: "PyImageSearch - Image colorfulness (Hasler & Suesstrunk 2003 metric)", URL: "https://pyimagesearch.com/2017/06/05/computing-image-colorfulness-with-opencv-and-python/"}
)

// ruleDef is the single source of truth for a check: weight, impact, label,
// documentation and a generic fix used in channel-level issue lists.
type ruleDef struct {
	model.Rule
	Fix string
}

func src(s ...model.Source) []model.Source { return s }

var ruleDefs = []ruleDef{
	// ---------------------------------------------------------------- title
	{model.Rule{ID: "title.length", Element: model.ElTitle, Label: "Title length", Impact: model.ImpactHigh, Weight: 18,
		Rationale: "Titles are truncated in feeds and search (roughly 60-70 characters on mobile). A 2026 study of 18,080 channels found 30-50 characters the best-performing band and 90+ characters consistently weaker; YouTube's hard limit is 100.",
		Pass:      "30-60 characters (full points); 61-70 still fine; 20-29 ok for gaming/entertainment/food; 71-90 warn; 91-100 fail; >100 impossible. Shorts: 15-60.",
		Sources:   src(srcAIR, srcTitleTips, srcEditSettings)}, "Rewrite the title to 30-60 characters with the key words first."},
	{model.Rule{ID: "title.keyword_front", Element: model.ElTitle, Label: "Main keyword front-loaded", Impact: model.ImpactHigh, Weight: 14,
		Rationale: "YouTube advises putting the most important words near the beginning because viewers may see only part of the title. Keyword position in the first 40% of the title correlated with better search performance; an exact keyword in the title gives a slight ranking edge.",
		Pass:      "The main keyword (the title phrase that is also in tags / description / channel topics; accent- and Greeklish-insensitive) starts in the first 40% of the title.",
		Sources:   src(srcTitleTips, srcAIR, srcBacklinko, srcDescTips)}, "Start the title with the main search phrase of the video."},
	{model.Rule{ID: "title.relevance", Element: model.ElTitle, Label: "Title matches description and tags", Impact: model.ImpactMedium, Weight: 10,
		Rationale: "YouTube recommends picking 1-2 main words and featuring them in both title and description; titles that promise something the video and metadata do not support risk the misleading-metadata / clickbait policy.",
		Pass:      ">= 50% of the title's content words also appear in the description or tags.",
		Sources:   src(srcDescTips, srcSpam)}, "Mention the title's key words in the first lines of the description and in the tags."},
	{model.Rule{ID: "title.caps", Element: model.ElTitle, Label: "ALL CAPS use", Impact: model.ImpactMedium, Weight: 10,
		Rationale: "YouTube's own guidance: limit ALL CAPS and use it to emphasise one element. Data shows caps help in gaming/entertainment but hurt credibility in education. Acronyms (GTA, ΠΑΟΚ, 4K) are ignored; Greek words in capitals are correctly written without accents.",
		Pass:      "At most one third of the words (of 4+ letters) in capitals; a fully capitalised title fails.",
		Sources:   src(srcTitleTips, srcAIR, srcGreekCaps)}, "Write the title in sentence case and keep capitals for one emphasised word."},
	{model.Rule{ID: "title.hook", Element: model.ElTitle, Label: "Curiosity / value hook", Impact: model.ImpactMedium, Weight: 9,
		Rationale: "Curiosity language was the only title pattern positive across all niches and channel sizes; brackets give a modest lift and specific numbers help in tech, business, fitness and food.",
		Pass:      "Contains at least one of: curiosity/emotional/power word (Greek or English list), a specific number, brackets, or a question.",
		Sources:   src(srcAIR, srcTitleTips, srcABTest)}, "Add a hook: a specific number, a bracket like [Οδηγός], or a curiosity phrase."},
	{model.Rule{ID: "title.duplicate", Element: model.ElTitle, Label: "Unique vs. other channel titles", Impact: model.ImpactMedium, Weight: 8,
		Rationale: "Near-identical titles compete with each other in search and suggested, and make it hard for viewers to tell videos apart.",
		Pass:      "Token Jaccard similarity with every other title of the channel < 0.6 (series titles that differ only by number get a warning).",
		Sources:   src(srcDescTips, srcTitleTips)}, "Give each video a distinct angle in the title, not only a new episode number."},
	{model.Rule{ID: "title.accents", Element: model.ElTitle, Label: "Greek accents (τόνοι)", Impact: model.ImpactMedium, Weight: 7,
		Rationale: "Lower-case Greek words of two or more syllables need a tonos; missing accents look careless to Greek viewers. Words in ALL CAPS are correctly accentless and are not flagged.",
		Pass:      "No lower-case multi-syllable Greek word without a tonos (synizesis words such as ποιος, μια, για are exempt).",
		Sources:   src(srcGreekCaps)}, "Add the missing accents (τόνους) to the Greek words in the title."},
	{model.Rule{ID: "title.punctuation", Element: model.ElTitle, Label: "Punctuation spam", Impact: model.ImpactLow, Weight: 6,
		Rationale: "Repeated !!! or ??? reads as clickbait and wastes visible characters.",
		Pass:      "No run of 2+ exclamation/question marks and at most 2 exclamation marks in total.",
		Sources:   src(srcTitleTips, srcSpam)}, "Use a single ! or ? at most."},
	{model.Rule{ID: "title.emoji", Element: model.ElTitle, Label: "Emoji count", Impact: model.ImpactLow, Weight: 6,
		Rationale: "YouTube advises limiting emoji and using them only to emphasise emotion; each emoji also costs visible title space.",
		Pass:      "0-2 emoji.",
		Sources:   src(srcTitleTips)}, "Keep at most 1-2 emoji in the title."},
	{model.Rule{ID: "title.word_count", Element: model.ElTitle, Label: "Word count", Impact: model.ImpactLow, Weight: 5,
		Rationale: "Very short titles carry too little search context; very long ones are truncated and hard to scan.",
		Pass:      "4-12 words (Shorts: 2-12).",
		Sources:   src(srcAIR, srcTitleTips)}, "Aim for 4-12 words."},
	{model.Rule{ID: "title.hashtags", Element: model.ElTitle, Label: "Hashtags in title", Impact: model.ImpactLow, Weight: 5,
		Rationale: "Hashtags in the title become links and take precious visible characters; they belong in the description (YouTube shows up to 3 above the title).",
		Pass:      "At most 1 hashtag in the title (Shorts: 2).",
		Sources:   src(srcHashtags)}, "Move the hashtags from the title to the end of the description."},
	{model.Rule{ID: "title.script", Element: model.ElTitle, Label: "Greek script for Greek channels", Impact: model.ImpactLow, Weight: 5,
		Rationale: "Greeks search in both Greek and Greeklish, and engines treat Greeklish as a different language. A Greek-script title reads natively; the Greeklish spellings can go into tags.",
		Pass:      "Greek channel titles are written in Greek script (Greeklish-only titles warn; English titles are noted).",
		Sources:   src(srcGreekSearch, srcGreeklish)}, "Write the title in Greek script and put the Greeklish spelling in the tags."},

	// ---------------------------------------------------------- description
	{model.Rule{ID: "description.length", Element: model.ElDescription, Label: "Description length", Impact: model.ImpactHigh, Weight: 14,
		Rationale: "Descriptions tell the algorithm and viewers what the video is about and are matched against search terms; a thin description gives YouTube little text to understand the video.",
		Pass:      ">= 250 words full points, 150+ pass; 80-149 warn; < 80 weak; over 5,000 characters is rejected. Shorts: >= 20 words.",
		Sources:   src(srcDescTips, srcEditSettings, srcAPIVideos)}, "Write at least 150-250 words that describe what the viewer will learn or see."},
	{model.Rule{ID: "description.hook", Element: model.ElDescription, Label: "First lines (above the fold)", Impact: model.ImpactHigh, Weight: 15,
		Rationale: "Only the first lines show before 'more' and in search; YouTube recommends using them to describe the video. A link or a channel template as the first line wastes that space.",
		Pass:      "The first ~150 characters are a sentence about this video (not a link or a repeated template line) and contain the main keyword.",
		Sources:   src(srcDescTips, srcBLChannel)}, "Open the description with one or two sentences about this video that include the main keyword."},
	{model.Rule{ID: "description.keywords", Element: model.ElDescription, Label: "Main keyword usage", Impact: model.ImpactMedium, Weight: 9,
		Rationale: "Feature 1-2 main words in both title and description; repeating them unnaturally is keyword stuffing, which YouTube's spam policies prohibit.",
		Pass:      "Main keyword appears 2-5 times (1 = warn, 0 = fail; 6-7 ok; 8+, or 6+ at > 4% of all words = stuffing).",
		Sources:   src(srcDescTips, srcSpam, srcBacklinko)}, "Use the main keyword 2-4 times naturally in the description."},
	{model.Rule{ID: "description.chapters", Element: model.ElDescription, Label: "Chapters (timestamps)", Impact: model.ImpactMedium, Weight: 10,
		Rationale: "Chapters help viewers navigate longer videos and appear in search. YouTube requires the first timestamp at 00:00, at least 3 timestamps in ascending order and chapters of at least 10 seconds.",
		Pass:      "Videos >= 4 min have valid chapters. Shorts and short videos are not judged.",
		Sources:   src(srcChapters, srcDescTips)}, "Add chapters: 00:00 Intro, then at least two more timestamps, each 10+ seconds apart."},
	{model.Rule{ID: "description.unique", Element: model.ElDescription, Label: "Unique text vs. template", Impact: model.ImpactMedium, Weight: 10,
		Rationale: "YouTube asks for a unique description per video so it stands out from similar videos; a description that is mostly the channel template adds no information.",
		Pass:      ">= 50% of the description text is unique to this video (lines repeated in 30%+ of the channel's other descriptions count as template).",
		Sources:   src(srcDescTips)}, "Write video-specific text above the shared template (socials, gear, links)."},
	{model.Rule{ID: "description.cta", Element: model.ElDescription, Label: "Call to action", Impact: model.ImpactMedium, Weight: 6,
		Rationale: "Asking viewers to subscribe, like or comment is explicitly allowed and 'subscriptions driven' correlates with rankings.",
		Pass:      "Contains a CTA in Greek or English (εγγραφή, κάνε like, σχολίασε, ακολούθησέ με, subscribe, comment ...).",
		Sources:   src(srcBacklinko, srcSpam)}, "Add one clear CTA, e.g. 'Κάνε εγγραφή για νέο βίντεο κάθε εβδομάδα'."},
	{model.Rule{ID: "description.stuffing", Element: model.ElDescription, Label: "No tag dumps / keyword stuffing", Impact: model.ImpactMedium, Weight: 7,
		Rationale: "Adding ordinary descriptive tags or repetitive sentences to the description is prohibited by YouTube's hashtag and spam policies and can lead to removal or penalties.",
		Pass:      "No comma-separated keyword lists, 'Tags:' blocks or one word repeated in > 5% of the text.",
		Sources:   src(srcHashtags, srcSpam, srcTags)}, "Delete the keyword list; put keywords in the Tags field instead."},
	{model.Rule{ID: "description.disclosure", Element: model.ElDescription, Label: "Affiliate disclosure", Impact: model.ImpactMedium, Weight: 5,
		Rationale: "Affiliate or sponsored links should be disclosed so viewers know the creator earns from them (trust, and advertising rules).",
		Pass:      "When affiliate links are present, a disclosure such as 'affiliate link', '#ad', 'χορηγία' or 'διαφήμιση' is present.",
		Sources:   src(srcSpam, srcExtLinks)}, "Add a line such as 'Οι σύνδεσμοι είναι affiliate - με στηρίζεις χωρίς επιπλέον κόστος'."},
	{model.Rule{ID: "description.hashtags", Element: model.ElDescription, Label: "Hashtags", Impact: model.ImpactLow, Weight: 5,
		Rationale: "Up to three hashtags are shown above the title; over-tagging makes them less relevant and can remove the video from search, and with more than 60 YouTube ignores every hashtag.",
		Pass:      "1-3 relevant hashtags (Shorts: up to 5); 4-15 warn; > 15 fail.",
		Sources:   src(srcHashtags)}, "Keep 1-3 relevant hashtags at the end of the description."},
	{model.Rule{ID: "description.structure", Element: model.ElDescription, Label: "Readable structure", Impact: model.ImpactLow, Weight: 4,
		Rationale: "Paragraphs, bullet lists and line breaks make the description scannable on mobile; YouTube supports bullets and formatting.",
		Pass:      "Longer descriptions (> 300 characters) use at least 3 lines / paragraph breaks.",
		Sources:   src(srcDescTips)}, "Split the description into short paragraphs or a bullet list."},

	// ----------------------------------------------------------------- tags
	{model.Rule{ID: "tags.count", Element: model.ElTags, Label: "Number of tags", Impact: model.ImpactHigh, Weight: 18,
		Rationale: "Tags play a minimal role in discovery but help with misspellings and variants (very relevant for Greek/Greeklish). A small focused set beats none or a dump.",
		Pass:      "5-15 tags; 3-4 or 16-25 ok-ish; 0 fails.",
		Sources:   src(srcTags, srcBacklinko)}, "Use 5-15 focused tags."},
	{model.Rule{ID: "tags.first", Element: model.ElTags, Label: "First tag = main keyword", Impact: model.ImpactMedium, Weight: 12,
		Rationale: "Including the target keyword as a tag may help slightly; the first tag is commonly the main phrase.",
		Pass:      "The first tag matches (or contains) the main keyword of the title.",
		Sources:   src(srcBacklinko, srcTags)}, "Make the main keyword of the title your first tag."},
	{model.Rule{ID: "tags.relevance", Element: model.ElTags, Label: "Relevant tags", Impact: model.ImpactMedium, Weight: 12,
		Rationale: "Unrelated tags are misleading metadata and dilute relevance.",
		Pass:      ">= 70% of tags share a word with the title or description (brand tag counts as relevant).",
		Sources:   src(srcSpam, srcTags)}, "Remove tags that are not about this video."},
	{model.Rule{ID: "tags.variants", Element: model.ElTags, Label: "Greek + Greeklish variants", Impact: model.ImpactMedium, Weight: 10,
		Rationale: "Tags are useful for spelling variants. Greek viewers search in Greek script and in Greeklish with several competing spellings, and engines treat the two as different languages.",
		Pass:      "Greek channels: at least one Greek-script tag and one Greeklish tag.",
		Sources:   src(srcTags, srcGreekSearch, srcGreeklish)}, "Add Greeklish spellings of the main keyword (e.g. 'syntages', 'sintages') next to the Greek tags."},
	{model.Rule{ID: "tags.length", Element: model.ElTags, Label: "Tag field length", Impact: model.ImpactMedium, Weight: 8,
		Rationale: "The tags field is limited to 500 characters (commas count, multi-word tags count their quotes); over the limit the save is rejected.",
		Pass:      "100-500 characters used (API counting).",
		Sources:   src(srcAPIVideos)}, "Keep the total tag length under 500 characters."},
	{model.Rule{ID: "tags.mix", Element: model.ElTags, Label: "Broad + long-tail mix", Impact: model.ImpactLow, Weight: 7,
		Rationale: "A mix of broad (1 word) and specific (2-4 words) tags covers both topic and exact queries.",
		Pass:      "At least one 1-word tag and one 2-4-word tag.",
		Sources:   src(srcTags, srcBacklinko)}, "Mix broad one-word tags with 2-4-word phrases."},
	{model.Rule{ID: "tags.brand", Element: model.ElTags, Label: "Channel / brand tag", Impact: model.ImpactLow, Weight: 6,
		Rationale: "A channel-name tag helps people searching for the creator and ties videos together.",
		Pass:      "One tag contains the channel name or handle.",
		Sources:   src(srcTags)}, "Add the channel name as a tag."},
	{model.Rule{ID: "tags.duplicates", Element: model.ElTags, Label: "No duplicate tags", Impact: model.ImpactLow, Weight: 5,
		Rationale: "Tags that differ only in accents or case waste the 500-character budget (search is accent-insensitive).",
		Pass:      "No duplicates after removing accents and case.",
		Sources:   src(srcAPIVideos)}, "Remove tags that differ only by accents or capital letters."},
	{model.Rule{ID: "tags.long", Element: model.ElTags, Label: "Tag shape", Impact: model.ImpactLow, Weight: 4,
		Rationale: "Tags longer than ~30 characters or 5 words rarely match real queries; '#' in tags is meaningless.",
		Pass:      "Every tag <= 30 characters, <= 5 words, without '#'.",
		Sources:   src(srcTags)}, "Shorten long tags to the phrase people actually search."},

	// ------------------------------------------------------------ thumbnail
	{model.Rule{ID: "thumbnail.custom", Element: model.ElThumbnail, Label: "Custom thumbnail", Impact: model.ImpactHigh, Weight: 18,
		Rationale: "YouTube: 90% of the best-performing videos have custom thumbnails.",
		Pass:      "A custom (designed) thumbnail is used. Shorts are not judged.",
		Sources:   src(srcTitleTips, srcThumbSpecs, srcABTest)}, "Upload a designed custom thumbnail instead of a frame grab."},
	{model.Rule{ID: "thumbnail.contrast", Element: model.ElThumbnail, Label: "Contrast", Impact: model.ImpactHigh, Weight: 11,
		Rationale: "High contrast was present in over half of 500 breakout thumbnails; flat images disappear in the feed.",
		Pass:      "RMS luma contrast >= 0.22 (0.16-0.22 warn, < 0.10 fail).",
		Sources:   src(srcVidIQThumbs, srcTitleTips)}, "Increase contrast: bright subject on a darker background, add an outline."},
	{model.Rule{ID: "thumbnail.mobile", Element: model.ElThumbnail, Label: "Mobile legibility", Impact: model.ImpactHigh, Weight: 11,
		Rationale: "Most views come from phones where a thumbnail is about 168x94 px; it must still read at that size.",
		Pass:      "Contrast after downscaling to 168x94 >= 0.20 (0.13-0.20 warn).",
		Sources:   src(srcVidIQThumbs, srcThumbSpecs)}, "Check the thumbnail at phone size: bigger subject, fewer elements, stronger contrast."},
	{model.Rule{ID: "thumbnail.focus", Element: model.ElThumbnail, Label: "Clear focal point", Impact: model.ImpactHigh, Weight: 11,
		Rationale: "Good thumbnails deliver one idea with one clear subject. Faces appear in ~69% of breakout thumbnails, but large datasets show faces are not universally better, so a clear subject (face or object) is what we reward.",
		Pass:      "A visible face (>= the top creators' p25 face size, ~3.7% of the frame) or a salient subject at least as concentrated as the top creators' median (focus >= ~0.2; 0.5 without a benchmark). Below their p25 focus (~0.13) with no face is a weak warning.",
		Sources:   src(srcVidIQThumbs, srcSEJFaces, srcTitleTips)}, "Build the thumbnail around one large subject (a face or the key object)."},
	{model.Rule{ID: "thumbnail.colorfulness", Element: model.ElThumbnail, Label: "Colorfulness", Impact: model.ImpactMedium, Weight: 9,
		Rationale: "Dynamic colour helps catch the eye (YouTube), measured with the Hasler-Suesstrunk colourfulness metric (perceptual scale from 'not' to 'extremely' colourful).",
		Pass:      "M >= 40 good, >= 60 strong; 25-40 warn; < 15 fail.",
		Sources:   src(srcHasler, srcTitleTips, srcVidIQThumbs)}, "Use bolder, complementary colours."},
	{model.Rule{ID: "thumbnail.text", Element: model.ElThumbnail, Label: "Text amount", Impact: model.ImpactMedium, Weight: 9,
		Rationale: "Breakout thumbnails use short overlay text (median 5 words, 3-5 recommended) in a large font; text-heavy thumbnails are unreadable on phones.",
		Pass:      "Text covers 2-25% of the image (no text = mild warning, > 40% fail).",
		Sources:   src(srcVidIQThumbs, srcTitleTips)}, "Use 2-4 big words, not sentences."},
	{model.Rule{ID: "thumbnail.resolution", Element: model.ElThumbnail, Label: "Resolution & aspect", Impact: model.ImpactMedium, Weight: 7,
		Rationale: "YouTube recommends the largest possible 16:9 image (min width 640 px; 1280x720 or more for HD).",
		Pass:      ">= 1280 px wide (HD/maxres available) and 16:9. Shorts: >= 640 px on the short side, any vertical ratio.",
		Sources:   src(srcThumbSpecs)}, "Export the thumbnail at 1280x720 or larger, 16:9."},
	{model.Rule{ID: "thumbnail.brightness", Element: model.ElThumbnail, Label: "Brightness", Impact: model.ImpactMedium, Weight: 7,
		Rationale: "Very dark thumbnails vanish in dark mode and small sizes; over-bright ones look washed out.",
		Pass:      "Mean luma 0.35-0.70 (0.25-0.80 warn).",
		Sources:   src(srcVidIQThumbs)}, "Brighten the subject (or darken a washed-out background)."},
	{model.Rule{ID: "thumbnail.clutter", Element: model.ElThumbnail, Label: "Clutter", Impact: model.ImpactMedium, Weight: 7,
		Rationale: "YouTube warns not to make the design too complex; a busy image reads as noise in a fraction of a second.",
		Pass:      "Calibrated on the international top creators of the benchmark (whose thumbnails are detailed renders): full points up to their median (~0.66), pass up to their p75 (~0.76), warn up to their p90 (~0.86), fail above. Without a benchmark: <= 0.45 pass, 0.45-0.65 warn.",
		Sources:   src(srcTitleTips, srcVidIQThumbs)}, "Remove background clutter and secondary elements."},
	{model.Rule{ID: "thumbnail.sharpness", Element: model.ElThumbnail, Label: "Sharpness", Impact: model.ImpactMedium, Weight: 6,
		Rationale: "Blurry frame grabs look low-effort; YouTube asks for the largest possible image.",
		Pass:      "Normalized Laplacian variance >= 0.35 (0.15-0.35 warn).",
		Sources:   src(srcThumbSpecs)}, "Use a sharp, high-resolution source image."},
	{model.Rule{ID: "thumbnail.duplicate", Element: model.ElThumbnail, Label: "Not a near-duplicate", Impact: model.ImpactMedium, Weight: 6,
		Rationale: "Re-using almost the same thumbnail makes new videos look like old ones in the feed.",
		Pass:      "dHash Hamming distance to every other channel thumbnail > 10 bits (<= 5 fail).",
		Sources:   src(srcTitleTips)}, "Design a visibly different thumbnail for each video."},
	{model.Rule{ID: "thumbnail.consistency", Element: model.ElThumbnail, Label: "Channel branding", Impact: model.ImpactLow, Weight: 5,
		Rationale: "YouTube suggests overlaying images with your branding; a recognisable palette helps subscribers spot your videos.",
		Pass:      "Shares at least one accent colour with the channel's recurring palette (needs 4+ analysed thumbnails).",
		Sources:   src(srcTitleTips)}, "Reuse your brand accent colour or frame style."},
	{model.Rule{ID: "thumbnail.saturation", Element: model.ElThumbnail, Label: "Saturation", Impact: model.ImpactLow, Weight: 4,
		Rationale: "Washed-out or neon-oversaturated images both look unprofessional.",
		Pass:      "Mean HSV saturation 0.20-0.80.",
		Sources:   src(srcVidIQThumbs)}, "Adjust saturation: more vivid if dull, calmer if neon."},
	{model.Rule{ID: "thumbnail.text_position", Element: model.ElThumbnail, Label: "Text clear of the time stamp", Impact: model.ImpactLow, Weight: 3,
		Rationale: "YouTube overlays the duration in the lower-right corner; text there gets covered.",
		Pass:      "No text box in the lower-right corner.",
		Sources:   src(srcVidIQThumbs)}, "Move the text away from the lower-right corner."},

	{model.Rule{ID: "thumbnail.text_size", Element: model.ElThumbnail, Label: "Text readable on a phone", Impact: model.ImpactHigh, Weight: 10,
		Rationale: "Most watch time is on phones, where a thumbnail can be as small as 168x94 px; text that cannot be read at that size does not exist. A line of h% of the thumbnail height is ~0.94*h px tall there, while phone UIs never go below 11-12 pt text. Top creators' main text is big: in our benchmark of 600 thumbnails of 24 top channels (Oct 2026) the tallest text line has a median of ~14% of the height (p25 ~11%, p10 ~7%), for international and Greek creators alike.",
		Pass:      "Tallest text line >= the top creators' p25 (~10.5% of the height, letters ~10 px at 168x94); full points from their median (~14%). Below their p10 (~7%, < 7 px letters) fails. A single tiny line at the frame edge (logo, price tag) only warns. Frame grabs and Shorts are not judged.",
		Sources:   src(srcVidIQThumbs, srcPaddyText, srcThumbTest, srcThumbSize, srcAppleType, srcMaterialType, srcYTMobile)}, "Make the main 2-4 words at least ~15% of the thumbnail height; remove secondary small text."},
	{model.Rule{ID: "thumbnail.text_amount", Element: model.ElThumbnail, Label: "Text lines & words", Impact: model.ImpactMedium, Weight: 5,
		Rationale: "Thumbnail text must be read in a split second: Paddy Galloway limits it to 1-4 words, vidIQ found a median of 5 words and that past six words text gets hard to read on mobile, and 1of10 found the best setups use no text or fewer than 10 characters. Top creators use one line (median), at most two or three.",
		Pass:      "<= 3 text lines and < 7 estimated words (3 lines need a big main line). 4 lines or 7-10 words warn, 5+ lines or 11+ words fail (top creators: median 1-2 lines and 2 words, p90 2-3 lines and 3-5 words). Words are estimated from the size of the text lines (no OCR).",
		Sources:   src(srcPaddyText, srcVidIQThumbs, src1of10Viral)}, "Keep one headline of 2-4 big words; drop the extra lines."},
	{model.Rule{ID: "thumbnail.face_size", Element: model.ElThumbnail, Label: "Face size", Impact: model.ImpactMedium, Weight: 7,
		Rationale: "An expression only reads on a phone when the face is big: vidIQ advises a face filling roughly a quarter to a third of the frame. In our top-creator benchmark the largest face (detector box, forehead to chin) has a median of ~6% of the frame area (~33% of the height), p25 ~3.7%, p10 ~1.8%.",
		Pass:      "Largest face >= the top creators' p25 (~3.7% of the frame, a quarter of the height); full points from their median (~6%). Below their p10 (~1.8%) fails. No face = not judged (faces are not required).",
		Sources:   src(srcVidIQThumbs, srcSEJFaces, srcPaddyText)}, "Crop closer: make one expressive face at least a quarter to a third of the thumbnail height."},
	{model.Rule{ID: "thumbnail.face_position", Element: model.ElThumbnail, Label: "Face placement", Impact: model.ImpactLow, Weight: 4,
		Rationale: "YouTube suggests the rule of thirds; the lower-right corner is covered by the duration stamp and the bottom edge by the progress bar, and a face cut by the frame side loses the expression.",
		Pass:      "The largest face is not cut by the side or bottom of the frame, does not overlap the duration-stamp corner (lower-right 22% x 20%) and its centre is not pushed against the side (< 12% / > 88%) or low (> 72% of the height). Centred or on a third line both pass.",
		Sources:   src(srcTitleTips, srcThumbSafe, srcVidIQThumbs)}, "Place the face on a third line, fully inside the frame and away from the lower-right corner."},
	{model.Rule{ID: "thumbnail.text_consistency", Element: model.ElThumbnail, Label: "Text style matches the channel", Impact: model.ImpactLow, Weight: 4,
		Rationale: "A consistent colour scheme, font, layout and text placement turns thumbnails into a brand that subscribers spot in the feed.",
		Pass:      "Compared with the channel's other thumbnails with text (4+ needed): the tallest line is within 1.8x of the channel median and, when the channel has a fixed text position (median spread <= 0.25), the text centre is within 0.3 of it. A thumbnail without text warns when 75%+ of the channel's thumbnails carry text.",
		Sources:   src(srcVidIQThumbs, srcThumbTest, srcTitleTips)}, "Use the channel's usual headline size and position."},
	{model.Rule{ID: "thumbnail.benchmark", Element: model.ElThumbnail, Label: "Compared with top creators", Impact: model.ImpactLow, Weight: 0,
		Rationale: "Where this thumbnail sits in the distributions of the top-creator benchmark (international and Greek groups, 600 thumbnails of 24 channels, newest long-form uploads, Oct 2026). Information only.",
		Pass:      "Informational: percentiles of text size, face size, contrast, colourfulness and clutter.",
		Sources:   src(srcVidIQThumbs)}, "Open the benchmark panel to see which measurements fall below top creators."},

	// ---------------------------------------------------------------- links
	{model.Rule{ID: "links.socials_present", Element: model.ElLinks, Label: "Socials present", Impact: model.ImpactHigh, Weight: 20,
		Rationale: "Every description is a landing page; the creator's official socials should be one tap away (YouTube recommends linking playlists, collaborators and profile links).",
		Pass:      ">= 80% of the creator's canonical socials are linked (without a configured profile: 2+ social links). Not judged for Shorts (links are not clickable there).",
		Sources:   src(srcDescTips, srcShortsLinks)}, "Add the socials block with all official accounts."},
	{model.Rule{ID: "links.wrong_account", Element: model.ElLinks, Label: "Links point to the right accounts", Impact: model.ImpactHigh, Weight: 16,
		Rationale: "Old or wrong handles send fans to dead or someone else's profiles.",
		Pass:      "Every social link of a platform in the profile points to the canonical account (guest credits next to the canonical link are allowed).",
		Sources:   src(srcExtLinks)}, "Replace outdated social links with the official ones (use Fix links)."},
	{model.Rule{ID: "links.broken", Element: model.ElLinks, Label: "No broken links", Impact: model.ImpactHigh, Weight: 16,
		Rationale: "Broken links waste clicks and look abandoned. 403/429 from bot-protected social sites are reported as unverifiable, not broken.",
		Pass:      "No link returns HTTP >= 400 or a network error.",
		Sources:   src(srcExtLinks)}, "Remove or update the broken links."},
	{model.Rule{ID: "links.above_fold", Element: model.ElLinks, Label: "Key link above the fold", Impact: model.ImpactMedium, Weight: 8,
		Rationale: "Only the first lines are visible before 'more'; if the video promotes a link it should be visible without expanding.",
		Pass:      "When the description has links, one appears within the first 3 lines.",
		Sources:   src(srcDescTips)}, "Put the most important link in line 2 or 3 of the description."},
	{model.Rule{ID: "links.consistency", Element: model.ElLinks, Label: "Consistent socials block", Impact: model.ImpactLow, Weight: 6,
		Rationale: "Viewers learn where to find the socials; a block that changes from video to video looks unmaintained.",
		Pass:      "Contains every social platform that 60%+ of the channel's other descriptions link.",
		Sources:   src(srcDescTips)}, "Use the same socials block in every description (YouTube default description)."},
	{model.Rule{ID: "links.shorteners", Element: model.ElLinks, Label: "Transparent links", Impact: model.ImpactLow, Weight: 5,
		Rationale: "Generic shorteners hide the destination, which reduces trust; YouTube's policies cover obfuscated links too.",
		Pass:      "No bit.ly / tinyurl-style shortened links.",
		Sources:   src(srcExtLinks)}, "Use the full destination URL (or a branded domain)."},
	{model.Rule{ID: "links.linktree", Element: model.ElLinks, Label: "Direct links, not only link-in-bio", Impact: model.ImpactLow, Weight: 5,
		Rationale: "A link-in-bio page adds an extra tap before the destination; YouTube descriptions have room for direct links.",
		Pass:      "A Linktree-style link is accompanied by direct links to the main platforms.",
		Sources:   src(srcDescTips)}, "Add direct links to your top 2-3 platforms next to the Linktree."},
	{model.Rule{ID: "links.plain_handles", Element: model.ElLinks, Label: "Socials as full links (clickable)", Impact: model.ImpactHigh, Weight: 10,
		Rationale: "YouTube turns full links to Instagram, TikTok, Facebook, X and other platforms into clickable buttons with the platform icon ('[icon] / name'). " +
			"A handle written as plain text ('Instagram: name', 'IG @name') is not clickable and gets no button, so viewers have to search for the account themselves.",
		Pass:    "Every social account in the description is a full link, e.g. https://www.instagram.com/name.",
		Sources: src(srcExtLinks)}, "Write each account as a full link, e.g. Instagram: https://www.instagram.com/name."},
	{model.Rule{ID: "links.email", Element: model.ElLinks, Label: "Business e-mail", Impact: model.ImpactLow, Weight: 5,
		Rationale: "Brands look for a contact e-mail in the description or About section.",
		Pass:      "A business e-mail is in the description (or at least on the channel).",
		Sources:   src(srcBLChannel)}, "Add a business e-mail, e.g. 'Συνεργασίες: name@domain.gr'."},

	// -------------------------------------------------------------- channel
	{model.Rule{ID: "channel.cadence", Element: model.ElChannel, Label: "Upload cadence", Impact: model.ImpactHigh, Weight: 15,
		Rationale: "YouTube calls a consistent, sustainable release schedule critical for building audience expectations.",
		Pass:      ">= 1 upload/week and last upload within 30 days (2-4/month ok; > 90 days inactive fails).",
		Sources:   src(srcUpload)}, "Publish on a regular schedule (at least weekly)."},
	{model.Rule{ID: "channel.about_length", Element: model.ElChannel, Label: "Channel description", Impact: model.ImpactMedium, Weight: 12,
		Rationale: "The channel description converts visitors to subscribers and helps channel search; the first 100-150 characters show in search.",
		Pass:      ">= 100 words (50-99 warn, empty fails).",
		Sources:   src(srcBLChannel)}, "Write a 100-200 word channel description: who it is for, what, how often."},
	{model.Rule{ID: "channel.links", Element: model.ElChannel, Label: "Channel profile links", Impact: model.ImpactMedium, Weight: 10,
		Rationale: "Profile links sit next to the Subscribe button and are the only clickable links for Shorts viewers.",
		Pass:      ">= 3 links in the channel's About/links section.",
		Sources:   src(srcShortsLinks, srcDescTips)}, "Add your main socials and website as channel profile links."},
	{model.Rule{ID: "channel.email", Element: model.ElChannel, Label: "Contact e-mail", Impact: model.ImpactMedium, Weight: 8,
		Rationale: "A public business e-mail makes sponsorship deals possible.",
		Pass:      "A business e-mail is public on the channel.",
		Sources:   src(srcBLChannel)}, "Add a business e-mail to the channel's About section."},
	{model.Rule{ID: "channel.about_keywords", Element: model.ElChannel, Label: "Keywords in channel description", Impact: model.ImpactMedium, Weight: 8,
		Rationale: "Keywords in the channel description help channel SEO; the opening sentence should state the positioning.",
		Pass:      "One of the channel's top topics appears in the first 150 characters.",
		Sources:   src(srcBLChannel)}, "Mention your main topic in the first sentence of the channel description."},
	{model.Rule{ID: "channel.keywords", Element: model.ElChannel, Label: "Channel keywords", Impact: model.ImpactLow, Weight: 6,
		Rationale: "Channel keywords (YouTube Studio > Settings) describe the channel's topics.",
		Pass:      ">= 5 channel keywords (Greek and Greeklish).",
		Sources:   src(srcTags)}, "Add 5-15 channel keywords in YouTube Studio settings."},
	{model.Rule{ID: "channel.handle", Element: model.ElChannel, Label: "Handle", Impact: model.ImpactLow, Weight: 5,
		Rationale: "A @handle makes the channel easy to mention and find.",
		Pass:      "The channel has a @handle.",
		Sources:   src(srcDescTips)}, "Claim a short @handle that matches your name on other platforms."},
	{model.Rule{ID: "channel.template", Element: model.ElChannel, Label: "Description template", Impact: model.ImpactLow, Weight: 6,
		Rationale: "A default description (socials, links) applied to every upload keeps information consistent.",
		Pass:      "The most common description block appears in >= 80% of videos.",
		Sources:   src(srcDescTips)}, "Set a default description template in YouTube Studio upload defaults."},
	{model.Rule{ID: "channel.thumb_style", Element: model.ElChannel, Label: "Thumbnail style consistency", Impact: model.ImpactLow, Weight: 6,
		Rationale: "Branding overlays and a recurring palette make thumbnails recognisable to subscribers.",
		Pass:      "A recurring accent colour appears in >= 40% of analysed thumbnails.",
		Sources:   src(srcTitleTips)}, "Pick 1-2 brand colours and use them in every thumbnail."},
	{model.Rule{ID: "channel.thumb_text_style", Element: model.ElChannel, Label: "Thumbnail text style", Impact: model.ImpactMedium, Weight: 6,
		Rationale: "A recognisable text style (same size and place, used consistently or not at all) helps subscribers spot new videos, and text that is typically too small fails on every upload at once.",
		Pass:      "With 4+ analysed thumbnails: the channel's median tallest text line is at least the top creators' p10 (~7% of the height); text is used consistently (in >= 70% or <= 30% of thumbnails); and among thumbnails with text the size spread (IQR / median) is <= 0.6 and the position spread <= 0.25.",
		Sources:   src(srcVidIQThumbs, srcThumbTest, srcPaddyText)}, "Pick one headline style: 2-4 big words (~15% of the height) in the same place on every thumbnail."},
	{model.Rule{ID: "channel.language", Element: model.ElChannel, Label: "Language consistency", Impact: model.ImpactLow, Weight: 6,
		Rationale: "Mixing languages confuses viewers and recommendations about who the channel is for.",
		Pass:      ">= 80% of titles in the channel's main language.",
		Sources:   src(srcGreekSearch)}, "Keep titles in one language (use YouTube's translations for others)."},
}

var ruleIndex = func() map[string]*ruleDef {
	m := make(map[string]*ruleDef, len(ruleDefs))
	for i := range ruleDefs {
		m[ruleDefs[i].ID] = &ruleDefs[i]
	}
	return m
}()

// Methodology lists every rule with rationale and sources.
func Methodology() []model.Rule {
	out := make([]model.Rule, len(ruleDefs))
	for i, r := range ruleDefs {
		out[i] = r.Rule
		out[i].Sources = append([]model.Source(nil), r.Sources...)
	}
	return out
}

// RuleFix returns the generic fix text of a rule ("" if unknown).
func RuleFix(id string) string {
	if r, ok := ruleIndex[id]; ok {
		return r.Fix
	}
	return ""
}
