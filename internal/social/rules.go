package social

import "kleos/internal/model"

// Version of the social rubric; bump when rules change.
const Version = 1

// Elements of the social rubric. Post elements (caption, hashtags, format)
// are scored per post and averaged over the latest posts for the account.
const (
	ElProfile     = "profile"
	ElBio         = "bio"
	ElLinks       = "links"
	ElCaption     = "caption"
	ElHashtags    = "hashtags"
	ElFormat      = "format"
	ElCadence     = "cadence"
	ElEngagement  = "engagement"
	ElConsistency = "consistency"
)

// Elements is the display order.
var Elements = []string{ElProfile, ElBio, ElLinks, ElCaption, ElHashtags, ElFormat, ElCadence, ElEngagement, ElConsistency}

// Weights of the elements in the overall score (ViewForge defaults, sum = 1):
// what people see first (profile, bio, captions) and what the apps say they
// rank on (format, cadence, engagement) weigh most.
var Weights = map[string]float64{
	ElProfile: 0.14, ElBio: 0.12, ElLinks: 0.10, ElCaption: 0.14, ElHashtags: 0.08,
	ElFormat: 0.12, ElCadence: 0.10, ElEngagement: 0.12, ElConsistency: 0.08,
}

// Rule is a rubric rule with the platform it applies to.
type Rule struct {
	model.Rule
	Platform string `json:"platform"` // instagram | tiktok | both
}

// Sources (opened and read for the rubric, Oct 2026; see docs/SOCIAL.md).
var (
	srcIGReelsLen   = model.Source{Title: "Instagram Help - Reels length: up to 20 minutes, Reels over 3 minutes are not recommended to new audiences", URL: "https://help.instagram.com/270963803047681"}
	srcIGReelsHowTo = model.Source{Title: "Instagram - How to make Reels (2026-09-28): hook early, captions, location, regular posting", URL: "https://about.instagram.com/blog/tips-and-tricks/how-to-make-instagram-reels"}
	srcIGRanking    = model.Source{Title: "Instagram - Ranking explained (2023-05-31): originality, watermarks, borders, 9:16 quality", URL: "https://about.instagram.com/blog/announcements/instagram-ranking-explained"}
	srcIGSearch     = model.Source{Title: "Instagram - How Instagram Search works (2021-08-25): search matches usernames, names, bios, captions, hashtags and places; keywords in the caption, not the comments", URL: "https://about.instagram.com/blog/announcements/break-down-how-instagram-search-works"}
	srcIGOriginal   = model.Source{Title: "Instagram Creators - Rewarding original creators (2026-04-30)", URL: "https://creators.instagram.com/blog/rewarding-original-creators-on-instagram"}
	srcIGBreak      = model.Source{Title: "Instagram Creators - Helping creators of all sizes break through (2025-02-26): post regularly, hook in 3 seconds", URL: "https://creators.instagram.com/blog/helping-creators-of-all-sizes-break-through"}
	srcIGHashtags   = model.Source{Title: "Instagram Help - Hashtags: up to 5 tags on a post", URL: "https://help.instagram.com/351460621611097"}
	srcIGHashtagCap = model.Source{Title: "Social Media Today - Instagram limits hashtags to 5 per post (2025-12-18)", URL: "https://www.socialmediatoday.com/news/instagram-implements-new-limits-on-hashtag-use/808309/"}
	srcIGBio        = model.Source{Title: "Instagram Help - Edit your profile: a bio of up to 150 characters", URL: "https://help.instagram.com/728994388226960"}
	srcIGLinksHelp  = model.Source{Title: "Instagram Help - Add up to 5 websites (links) to your profile", URL: "https://www.facebook.com/help/instagram/android-app/362497417173378/"}
	srcIGLinks      = model.Source{Title: "TechCrunch - Instagram supports up to 5 links in bio (2023-04-18)", URL: "https://techcrunch.com/2023/04/18/instagram-takes-on-linktree-and-others-with-support-for-up-to-5-links-in-bio/"}
	srcIGPro        = model.Source{Title: "Instagram Help - Professional accounts and trial reels", URL: "https://help.instagram.com/1013292530224018"}
	srcIGGoogle     = model.Source{Title: "PPC Land - Public professional Instagram content indexed by search engines from 2025-07-10", URL: "https://ppc.land/instagram-content-becomes-searchable-on-google-starting-july-10/"}
	srcIGPhoto      = model.Source{Title: "Instagram Help - Add or change your profile picture", URL: "https://www.facebook.com/help/instagram/1119629518070395/"}
	srcIGMediaAPI   = model.Source{Title: "Instagram Graph API - IG User media: captions up to 2,200 characters", URL: "https://developers.facebook.com/docs/instagram-platform/instagram-graph-api/reference/ig-user/media"}
	srcMetaReelsAds = model.Source{Title: "Meta Ads Guide - Instagram Reels: 9:16, 1080x1920, 125-character primary text", URL: "https://www.facebook.com/business/ads-guide/update/video/instagram-reels"}
	srcIGSignals    = model.Source{Title: "Social Media Today - Mosseri: watch time, likes per reach and sends per reach are the key signals (2025-01-22)", URL: "https://www.socialmediatoday.com/news/instagram-shares-algorithm-insights-2025/738034/"}
	srcIGGrid       = model.Source{Title: "Business Today - 3-minute Reels and a rectangular profile grid (2025-01-21)", URL: "https://www.businesstoday.in/technology/news/story/instagram-head-announces-big-changes-3-minute-reels-and-new-look-for-profile-grid-461527-2025-01-21"}
	srcIG34         = model.Source{Title: "India Today - Instagram allows 3:4 photos without crop (2025-05-30)", URL: "https://www.indiatoday.in/technology/news/story/instagram-no-longer-all-square-will-now-allow-34-photos-without-crop-2732974-2025-05-30"}
	srcIGSizes      = model.Source{Title: "Instagram Help - Photo sizes and aspect ratios", URL: "https://help.instagram.com/1631821640426723"}
	srcSIReels      = model.Source{Title: "Socialinsider - Instagram Reels length study, 9,771,822 Reels of brands with 1K-1M followers, Jan-Jun 2026: engagement per follower 0.28-0.35% (45-60 s best), 0.15% over 3 min", URL: "https://www.socialinsider.io/blog/instagram-reels-length/"}
	srcBufferIG     = model.Source{Title: "Buffer - How often to post on Instagram (2M+ posts, 100K+ accounts, 2025-08-13): 3-5 posts a week", URL: "https://buffer.com/resources/how-often-to-post-on-instagram/"}
	srcTTBio        = model.Source{Title: "TikTok Support - Bios cannot exceed 80 characters", URL: "https://www.tiktok.com/support/faq_detail?id=7096681482017692162"}
	srcTTLinks      = model.Source{Title: "TikTok Support - Website link needs 1,000 followers or a business account; links that open other social apps are not supported", URL: "https://support.tiktok.com/en/getting-started/setting-up-your-profile/linking-another-social-media-account"}
	srcTTUsername   = model.Source{Title: "TikTok Support - Changing your username (2-24 characters: letters, numbers, underscores, periods; no period at the end)", URL: "https://support.tiktok.com/en/using-tiktok/exploring-videos/changing-your-username"}
	srcTTNickname   = model.Source{Title: "TikTok Support - Changing your nickname (up to 30 characters)", URL: "https://support.tiktok.com/en/getting-started/setting-up-your-profile/changing-your-nickname"}
	srcTTCamera     = model.Source{Title: "TikTok Support - Camera tools: record up to 10 minutes, upload up to 60 minutes", URL: "https://support.tiktok.com/en/using-tiktok/creating-videos/camera-tools"}
	srcTTRecommend  = model.Source{Title: "TikTok Support - How TikTok recommends content (captions, sounds, hashtags; language and country)", URL: "https://support.tiktok.com/en/using-tiktok/exploring-videos/how-tiktok-recommends-content"}
	srcTTSearch     = model.Source{Title: "TikTok Creator Academy - Getting discovered with Search (2026-08-18): the searched term in caption, voiceover and on-screen text", URL: "https://www.tiktok.com/creator-academy/en/article/Getting-discovered-with-Search"}
	srcTTElements   = model.Source{Title: "TikTok Creator Academy - Elements of a TikTok video (2026-08-18): 2-3 relevant hashtags, hook within 5 seconds", URL: "https://www.tiktok.com/creator-academy/article/elements-of-tiktok-video"}
	srcTTCovers     = model.Source{Title: "TikTok Creator Academy - Video covers (2026-08-18): 9:16, 1080x1920", URL: "https://www.tiktok.com/creator-academy/article/video-covers-thumbnails"}
	srcTTRewards    = model.Source{Title: "TikTok Support - Creator Rewards Program: videos over 1 minute, 10K followers", URL: "https://support.tiktok.com/en/business-and-creator/creator-rewards-program/creator-rewards-program"}
	srcTTPostAPI    = model.Source{Title: "TikTok for Developers - Content Posting API: caption up to 2,200 UTF-16 units", URL: "https://developers.tiktok.com/doc/content-posting-api-reference-direct-post"}
	srcTTPhotoPost  = model.Source{Title: "TikTok Creator Academy - Photo posting: captions up to 4,000 characters", URL: "https://www.tiktok.com/creator-academy/article/photo-posting"}
	srcTTHashtagCap = model.Source{Title: "Social Media Today - TikTok enforces a five-hashtag limit (2025-08-17)", URL: "https://www.socialmediatoday.com/news/tiktok-implements-five-hashtag-limit-per-post/757857/"}
	srcSITikTok     = model.Source{Title: "Socialinsider - TikTok video length study, 8,000,795 videos of brands with 1K-1M followers, Jan-Jun 2026: engagement per view 4.2-6.0%, 15-30 s best engagement, 120-180 s most views", URL: "https://www.socialinsider.io/blog/how-long-are-tiktok-videos/"}
	srcBufferTT     = model.Source{Title: "Buffer - How often to post on TikTok (11.4M posts, 150K+ accounts, 2025-10-08): 2-5 posts a week +17% views per post vs 1", URL: "https://buffer.com/resources/how-often-should-you-post-on-tiktok/"}
	srcTTPhoto      = model.Source{Title: "TikTok Support - Adding a profile photo or video", URL: "https://support.tiktok.com/en/getting-started/setting-up-your-profile/adding-a-profile-photo-or-video"}
	srcYTHandles    = model.Source{Title: "YouTube Help - Handles: 3-30 characters, letters, numbers, underscores, hyphens, periods", URL: "https://support.google.com/youtube/answer/11585688"}
)

func srcs(s ...model.Source) []model.Source { return s }

func rule(platform, id, element, label, impact string, weight float64, rationale, pass, fix string, sources ...model.Source) Rule {
	return Rule{Rule: model.Rule{ID: id, Element: element, Label: label, Impact: impact, Weight: weight,
		Rationale: rationale, Pass: pass, Fix: fix, Sources: srcs(sources...)}, Platform: platform}
}

const (
	high = model.ImpactHigh
	med  = model.ImpactMedium
	low  = model.ImpactLow
	both = "both"
)

var ruleDefs = []Rule{
	// ----------------------------------------------------------- Instagram
	rule(Instagram, "ig.profile.name_keyword", ElProfile, "Name holds a topic keyword", high, 10,
		"Instagram Search matches what people type against usernames, names, bios, captions, hashtags and places. The Name field is searchable and can say what the account is about.",
		"The Name has the creator's name plus at least one topic keyword that is not already in the username (accent- and Greeklish-insensitive).",
		"Write the Name as “Your name | topic” (e.g. “Maria | Greek recipes”) so the topic is searchable.", srcIGSearch),
	rule(Instagram, "ig.profile.professional", ElProfile, "Professional account", high, 10,
		"Creator and Business accounts get insights, trial reels and (public professional accounts, 18+) indexing by search engines since 2025-07-10; the Instagram API only works with them.",
		"Account type Creator or Business.",
		"Switch to a Creator account (Settings → Account type and tools → Switch to professional account).", srcIGPro, srcIGGoogle),
	rule(Instagram, "ig.profile.photo", ElProfile, "Profile photo", low, 3,
		"UNVERIFIED effect: no official data on profile photos was found, so only a missing photo is flagged, with low weight.",
		"A profile photo is set.",
		"Add a profile photo (face or logo, centred, no small text).", srcIGPhoto),
	rule(Instagram, "ig.bio.length", ElBio, "Bio length", med, 6,
		"The bio holds up to 150 characters (spaces, emoji and line breaks count). A very short bio cannot say what the account is about and where to go next.",
		"40-150 characters (150 is Instagram's limit; the 40 floor is a ViewForge heuristic).",
		"Use the bio's 150 characters: who you are, the topic, and where to watch more.", srcIGBio),
	rule(Instagram, "ig.bio.value_cta", ElBio, "Bio: topic keyword and call to action", high, 10,
		"Instagram recommends relevant keywords (and the location for local accounts) in the bio for Search. A call to action that points at the link turns profile visits into views elsewhere (heuristic).",
		"The bio contains a topic keyword AND a call to action (link, watch, subscribe, 👇 ...).",
		"Put the main topic word in the bio and end with a call to action that points at the link (e.g. “New video every Friday 👇”).", srcIGSearch),
	rule(Instagram, "ig.links.count", ElLinks, "Link in bio", high, 10,
		"A profile can show up to 5 links; without one, profile visitors have no way to the creator's YouTube channel or site.",
		"At least one link in the profile (ViewForge sees the first link only), at most 5.",
		"Add a link to the profile (Edit profile → Links → Add external link).", srcIGLinksHelp, srcIGLinks),
	rule(Instagram, "ig.links.own_hub", ElLinks, "First link goes to the creator's own channel or site", med, 7,
		"The first link is the one shown; it should lead to the creator's own YouTube channel or website rather than a third-party page.",
		"The first link is the creator's YouTube channel or own website (a link hub such as Linktree counts half).",
		"Make the first bio link the YouTube channel (youtube.com/@handle) or the creator's own site.", srcIGLinks),
	rule(Instagram, "ig.caption.first_line", ElCaption, "Keyword and hook in the first 125 characters", high, 10,
		"Captions are searchable; only the start is shown before “more”. Meta's own Reels guideline is 125 characters of primary text (the organic fold is unverified).",
		"A topic keyword (or the post's own hashtag topic) appears in the first 125 characters, with real words (not only hashtags or emoji).",
		"Start the caption with the main keyword and the hook in the first line (under 125 characters).", srcIGSearch, srcMetaReelsAds),
	rule(Instagram, "ig.caption.keywords_where", ElCaption, "Keywords and hashtags in the caption", med, 7,
		"Instagram says keywords and hashtags count for Search when they are in the caption, not in the comments.",
		"The caption contains at least one topic keyword or topical hashtag.",
		"Write the keywords and hashtags in the caption itself, not in the first comment.", srcIGSearch),
	rule(Instagram, "ig.caption.cta", ElCaption, "Asks for a send, save or reply", med, 6,
		"Sends per reach is one of the three signals Instagram's head named for reach to non-followers (with watch time and likes per reach).",
		"The caption asks the viewer to send, save, share, comment or answer a question.",
		"End the caption with one ask: send it to a friend, save it, or answer a question.", srcIGSignals),
	rule(Instagram, "ig.caption.length", ElCaption, "Caption within 2,200 characters", low, 3,
		"Instagram's caption limit is 2,200 characters.",
		"At most 2,200 characters.",
		"Shorten the caption to 2,200 characters or less.", srcIGMediaAPI),
	rule(Instagram, "ig.hashtags.count", ElHashtags, "1-5 topical hashtags", med, 8,
		"Since 2025-12-18 Instagram accepts at most 5 hashtags per post; generic tags such as #explore or #reels describe no topic.",
		"1-5 hashtags, none generic. More than 5 fails (new posts cannot have them).",
		"Use 3-5 topical hashtags (what the post is about) and drop #explore / #reels style tags.", srcIGHashtags, srcIGHashtagCap),
	rule(Instagram, "ig.reel.length_reach", ElFormat, "Reel short enough to be recommended", high, 10,
		"Reels can be up to 20 minutes, but Reels over 3 minutes are not recommended to new audiences.",
		"Reels and videos up to 180 seconds (when ViewForge knows the duration).",
		"Keep Reels at 3 minutes or less; split longer videos into parts.", srcIGReelsLen, srcIGGrid),
	rule(Instagram, "ig.reel.length_sweet", ElFormat, "Reel length sweet spot", med, 6,
		"In 9.77M Reels (Jan-Jun 2026) 45-60 s had the highest engagement (0.35%) and median views (10,374); over 3 minutes dropped to 0.15%.",
		"15-90 seconds; 90-180 s and under 15 s warn.",
		"Aim for 15-90 seconds (45-60 s performed best in 2026 data).", srcSIReels, srcIGReelsHowTo),
	rule(Instagram, "ig.reel.format", ElFormat, "Vertical 9:16 (photos 3:4 or 4:5)", high, 10,
		"Instagram ranks low-resolution and non-vertical Reels lower; Reels are 9:16 (1080x1920). Photos fill the rectangular grid at 3:4 (since 2025) or 4:5.",
		"Reels 9:16 (±2%); photos and carousels portrait 3:4 or 4:5. Measured on the cover image when the video size is unknown.",
		"Export Reels at 1080x1920 (9:16) and photos at 1080x1440 (3:4).", srcIGRanking, srcMetaReelsAds, srcIG34, srcIGSizes),
	rule(Instagram, "ig.cadence.weekly", ElCadence, "Posts per week", high, 10,
		"Buffer's analysis of 2M+ posts found 3-5 posts a week grew reach most; Instagram advises posting regularly.",
		"3+ feed posts or Reels a week over the last 28 days pass; 1-3 warn; under 1 fails.",
		"Post at least 3 times a week (Reels and feed posts); schedule them ahead.", srcBufferIG, srcIGBreak),
	rule(Instagram, "ig.engagement.rate", ElEngagement, "Engagement per follower vs. 2026 benchmark", med, 10,
		"Socialinsider's 2026 study of 9.77M Reels (brands, 1K-1M followers) measured (likes + comments) / followers per Reel by length: 0.28-0.35%, 0.15% over 3 minutes. Creators usually engage more than brands, so this is a floor.",
		"Median over the last Reels of (likes + comments) / followers divided by the benchmark of the Reel's length bracket (0.30% when the length is unknown): 1.0 or more passes.",
		"Lift engagement: hook in the first 3 seconds, one clear ask per caption, reply to comments in the first hour.", srcSIReels, srcIGSignals),
	rule(Instagram, "ig.reel.signals", ElEngagement, "Watch time, likes per reach, sends per reach", high, 0,
		"Instagram's head named average watch time, likes per reach and sends per reach as the top signals (sends matter most for non-followers). They need the creator's insights (Instagram Login); there is no official threshold, so they are reported, not scored.",
		"Reported when the account is connected.",
		"Connect the Instagram account to see watch time, likes per reach and sends per reach per Reel.", srcIGSignals),

	// --------------------------------------------------------------- TikTok
	rule(TikTok, "tt.profile.username", ElProfile, "Valid, clean username", med, 6,
		"TikTok usernames have 2-24 characters (letters, numbers, underscores, periods) and cannot end with a period; they can be changed once every 30 days.",
		"2-24 characters of [a-z0-9_.], no trailing period, no run of 3+ digits.",
		"Pick a clean username close to the YouTube handle (letters, at most one separator).", srcTTUsername),
	rule(TikTok, "tt.profile.name_keyword", ElProfile, "Nickname holds a topic keyword", med, 8,
		"The nickname (up to 30 characters, changeable every 7 days) is shown on the profile and in search; TikTok search weighs the match of the searched term most.",
		"The nickname has a topic keyword not already in the username, within 30 characters.",
		"Write the nickname as “Name | topic” within 30 characters.", srcTTNickname, srcTTSearch),
	rule(TikTok, "tt.profile.photo", ElProfile, "Profile photo", low, 3,
		"UNVERIFIED effect: no official data on profile photos was found, so only a missing photo is flagged, with low weight.",
		"A profile photo or video is set.",
		"Add a profile photo (face or logo, centred).", srcTTPhoto),
	rule(TikTok, "tt.bio.length", ElBio, "Bio within 80 characters", med, 6,
		"TikTok bios cannot exceed 80 characters; an empty bio says nothing about the account.",
		"1-80 characters.",
		"Write a bio of up to 80 characters: the topic and where to watch more.", srcTTBio),
	rule(TikTok, "tt.bio.value_cta", ElBio, "Bio: topic keyword and call to action", med, 8,
		"With only 80 characters the bio should name the niche and say what to do next (heuristic; TikTok search weighs term match).",
		"The bio contains a topic keyword AND a call to action.",
		"Name the niche in the bio and add a short call to action (e.g. “Full videos on YouTube 👇”).", srcTTBio, srcTTSearch),
	rule(TikTok, "tt.links.eligible", ElLinks, "Website link in the profile", high, 10,
		"Personal accounts can add a website link from 1,000 followers (business accounts always).",
		"A website link is set; under 1,000 followers it is not required (info).",
		"Add the YouTube channel as the website link in Edit profile.", srcTTLinks),
	rule(TikTok, "tt.links.direct", ElLinks, "Direct link, no chains", med, 7,
		"TikTok wants links that go straight to the destination; link chains and links that open other social apps are not supported.",
		"The link is the creator's YouTube channel or own site (a link hub counts half; shorteners and redirects fail).",
		"Link straight to youtube.com/@handle (or the own site), not through a shortener.", srcTTLinks),
	rule(TikTok, "tt.caption.keywords", ElCaption, "Searched term in the caption", high, 10,
		"TikTok search matches the searched term in the caption, the voiceover and the on-screen text; the term match weighs most. ViewForge can only read the caption.",
		"A topic keyword appears in the caption text (not only inside a hashtag).",
		"Write the main search term in the caption (and say it in the video).", srcTTSearch, srcTTRecommend),
	rule(TikTok, "tt.caption.length", ElCaption, "Caption within the limit", low, 3,
		"Captions posted through the API are limited to 2,200 UTF-16 units; the app allows 4,000 characters.",
		"At most 2,200 UTF-16 units; 2,201-4,000 warn; more fails.",
		"Keep the caption under 2,200 characters.", srcTTPostAPI, srcTTPhotoPost),
	rule(TikTok, "tt.hashtags.count", ElHashtags, "2-3 relevant hashtags", med, 8,
		"TikTok's Creator Academy recommends 2-3 relevant hashtags; a 5-hashtag cap has been enforced since 2025-08.",
		"2-3 topical hashtags pass; 1 or 4-5 warn; none or more than 5 fail. Generic tags (#fyp, #foryou) do not count as topical.",
		"Use 2-3 hashtags that name the topic (not #fyp / #foryou).", srcTTElements, srcTTHashtagCap),
	rule(TikTok, "tt.reel.format", ElFormat, "Vertical 9:16", high, 10,
		"TikTok's guidance is vertical 9:16 video at 1080x1920.",
		"9:16 (±2%) pass; vertical but under 1080 px wide warns (as reported by TikTok); square or landscape fails.",
		"Shoot and export vertical 1080x1920 (9:16).", srcTTCovers),
	rule(TikTok, "tt.reel.length", ElFormat, "Video length sweet spots", med, 6,
		"In 8.0M TikTok videos (Jan-Jun 2026) 15-30 s had the highest engagement per view (6.0%) and 120-180 s the most median views (11,136). TikTok allows 10 minutes in-app and 60 minutes on upload.",
		"15-30 s or 120-180 s pass; other lengths warn.",
		"Plan either short 15-30 s videos (engagement) or 2-3 minute videos (views).", srcSITikTok, srcTTCamera),
	rule(TikTok, "tt.reel.monetize_len", ElFormat, "Long enough for Creator Rewards", low, 3,
		"The Creator Rewards Program pays for original videos over 1 minute (10K+ followers).",
		"Over 60 seconds (only counted from 10,000 followers).",
		"Make the main videos longer than 1 minute to qualify for Creator Rewards.", srcTTRewards),
	rule(TikTok, "tt.cadence.weekly", ElCadence, "Posts per week", high, 10,
		"Buffer's analysis of 11.4M TikTok posts: 2-5 posts a week gave +17% views per post compared to 1 a week, 6-10 +29%.",
		"2+ videos a week over the last 28 days pass; 1-2 warn; under 1 fails.",
		"Post at least 2-5 videos a week.", srcBufferTT),
	rule(TikTok, "tt.engagement.rate", ElEngagement, "Engagement per view vs. 2026 benchmark", med, 10,
		"Socialinsider's 2026 study of 8.0M TikTok videos (brands, 1K-1M followers) measured (likes + comments + shares) / views per video by length: 4.2-6.0%.",
		"Median over the last videos of the engagement per view divided by the benchmark of the video's length bracket: 1.0 or more passes.",
		"Lift engagement: hook in the first seconds, ask a question, reply to comments with videos.", srcSITikTok),

	// ------------------------------------------------------- cross-platform
	rule(both, "cross.handle.same", ElConsistency, "Same handle as YouTube and the other apps", med, 8,
		"One handle everywhere lets viewers find the creator on every app. YouTube allows hyphens and Greek, TikTok no hyphens: the common form is 3-24 Latin characters of [a-z0-9._].",
		"Identical to the YouTube handle and the other platform's handle; equal apart from . _ - warns.",
		"Use the same handle on YouTube, Instagram and TikTok (3-24 characters, letters, numbers, . and _).", srcYTHandles, srcTTUsername, srcIGSearch),
	rule(both, "cross.links.mesh", ElConsistency, "Linked both ways with YouTube", med, 8,
		"Each profile should send viewers to the others: the Instagram bio links to YouTube (and TikTok), the TikTok website to YouTube, and the YouTube channel links back (the creator's official socials in ViewForge).",
		"Every applicable link exists: this app → YouTube, Instagram → TikTok, YouTube → this account.",
		"Link the profile to the YouTube channel and add this account to the official socials of the creator.", srcIGLinks, srcTTLinks),
}

var ruleIndex = func() map[string]*Rule {
	m := make(map[string]*Rule, len(ruleDefs))
	for i := range ruleDefs {
		m[ruleDefs[i].ID] = &ruleDefs[i]
	}
	return m
}()

// Methodology lists every rule with rationale, pass criteria, fix and sources.
func Methodology() []Rule {
	out := make([]Rule, len(ruleDefs))
	for i, r := range ruleDefs {
		out[i] = r
		out[i].Sources = append([]model.Source(nil), r.Sources...)
	}
	return out
}

// RuleFix returns the generic fix of a rule ("" if unknown).
func RuleFix(id string) string {
	if r, ok := ruleIndex[id]; ok {
		return r.Fix
	}
	return ""
}
