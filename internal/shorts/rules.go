// Package shorts rates the viral potential of a Short (a clip cut from a long
// video) from 1 to 10: measured signals of the clip, blended with an AI
// review, with fixes and sources for every check. The rubric was researched
// on 2026-10-29 (docs: /api/shorts/methodology).
package shorts

import "kleos/internal/model"

// Platforms a clip is rated for.
const (
	YouTube = "youtube"
	Reels   = "reels"
	TikTok  = "tiktok"
)

// Elements of the rubric with their weight in the measured score.
var elementWeights = map[string]float64{
	"hook": 0.22, "pacing": 0.12, "visual": 0.12, "replay": 0.12, "length": 0.10,
	"captions": 0.10, "audio": 0.08, "story": 0.06, "metadata": 0.05, "loop": 0.03,
}

// Elements in display order.
var Elements = []string{"hook", "story", "length", "pacing", "visual", "captions", "audio", "replay", "loop", "metadata"}

// Rule documents one check for the Methodology page.
type Rule struct {
	ID        string         `json:"id"`
	Element   string         `json:"element"`
	Label     string         `json:"label"`
	Impact    string         `json:"impact"`
	Platforms []string       `json:"platforms,omitempty"` // empty = all
	Pass      string         `json:"pass"`
	Fix       string         `json:"fix"`
	Sources   []model.Source `json:"sources"`
}

func src(title, url string) model.Source { return model.Source{Title: title, URL: url} }

var (
	srcYTRanking  = src("YouTube Help: Search & discovery tips for Shorts (viewed vs swiped away, avg. % viewed, likes, surveys)", "https://support.google.com/youtube/answer/11914225")
	srcYT3min     = src("YouTube Blog: Shorts up to 3 minutes (2024-10-03)", "https://blog.youtube/news-and-events/tall-updates-coming-to-shorts/")
	srcYTContent  = src("YouTube Help: three-minute Shorts and Content ID", "https://support.google.com/youtube/answer/15424877")
	srcYTReplayed = src("YouTube Help: Most replayed", "https://support.google.com/youtube/answer/12825599")
	srcYTViews    = src("YouTube Help: Shorts views and engaged views (2025-03-31)", "https://support.google.com/youtube/answer/10059070")
	srcYTGreekCC  = src("YouTube Help: automatic captions languages (Greek included)", "https://support.google.com/youtube/answer/6373554")
	srcCHI2024    = src("Zannettou et al., CHI 2024: 9.2M TikTok views, 24% skipped before 20% of the video", "https://homes.cs.washington.edu/~franzi/pdf/zannettou-tiktok-chi24.pdf")
	srcNielsen    = src("Facebook + Nielsen 2016: 47% of video value in the first 3 seconds; captions +12% view time", "https://www.facebook.com/business/news/updated-features-for-video-ads/")
	srcEmplifi    = src("Emplifi 2026 (10,110 Reels): speech and a face in the first 3 s, loops", "https://socialmediatoday.com/news/human-speech-and-presence-help-drive-reels-engagement/815381")
	srcIGHook     = src("Instagram Creators 2025-02-26: hook in the first 3 seconds", "https://creators.instagram.com/blog/helping-creators-of-all-sizes-break-through")
	srcTTElements = src("TikTok Creator Academy 2026-08-18: hook within 5 s, keywords in caption, voice and text", "https://www.tiktok.com/creator-academy/article/elements-of-tiktok-video")
	srcTTLong     = src("TikTok Creator Academy 2026-10-13: repurposing long videos (new hook, 9:16, captions)", "https://www.tiktok.com/creator-academy/en/article/long-to-short-form")
	srcTTFill     = src("TikTok Creator Academy 2026-08-18: fill the screen, blurry bars show another app", "https://www.tiktok.com/creator-academy/en/article/fill-the-screen")
	srcKuiken     = src("Kuiken et al., Digital Journalism 2017: forward-reference words raise clicks, questions lower them", "https://pure.uva.nl/ws/files/20924776/Effective_Headlines_of_Newspaper_Articles_in_a_Digital_Environment.pdf")
	srcBerger     = src("Berger & Milkman, JMR 2012: awe +30%, anger +34% sharing odds", "https://faculty.wharton.upenn.edu/wp-content/uploads/2011/11/Virality.pdf")
	srcRobertson  = src("Robertson et al., Nature Human Behaviour 2023: +2.3% CTR per negative word", "https://doi.org/10.1038/s41562-023-01538-4")
	srcQuso       = src("Quso.ai 2026: 108,138 Shorts, median views peak at 11-20 s", "https://quso.ai/research/youtube-shorts-length")
	srcSocialIGL  = src("Socialinsider 2026: 9.77M Reels, 45-60 s best", "https://socialinsider.io/blog/instagram-reels-length/")
	srcIGLength   = src("Instagram Help: Reels over 3 minutes are not recommended to new audiences", "https://help.instagram.com/270963803047681")
	srcBuffer     = src("Buffer 2025: 1.1M TikToks, 60 s+ = +43% reach", "https://buffer.com/resources/longer-tiktoks-get-more-views-data/")
	srcTTRewards  = src("TikTok Creator Rewards: original videos over 1 minute", "https://www.tiktok.com/creator-academy/en/article/creator-rewards-program")
	srcGuo        = src("Guo, Kim & Rubin 2014: faster speech up to 2x engagement; talking head beats slides", "https://up.csail.mit.edu/other-pubs/las2014-pguo-engagement.pdf")
	srcRodero     = src("Rodero, J. Advertising Research 2020: about 180 words per minute works best", "https://thearf.org/access-knowledge-2/publications/journal-of-advertising-research/do-your-ads-talk-too-fast-to-your-audio-audience-how-speech-rates-of-audio-commercials-influence-cognitive-and-physiological-outcomes/")
	srcDost       = src("Dost & Huang 2026: top talking-head TikToks average 0.37 cuts/s", "https://archives.marketing-trends-congress.com/2026/pages/PDF/paper_professor_DOST_HUANG.pdf")
	srcYang       = src("Yang et al., JTAER 2025: 12,842 Douyin videos, visual variation and moderate vocal energy", "https://doi.org/10.3390/jtaer20020069")
	srcAES        = src("AES TD1008: speech about -18 LUFS, true peak at most -1 dBTP", "https://www.soundeducation.fm/specs/aes-td1008/")
	srcBakhshi    = src("Bakhshi et al., CHI 2014: faces +38% likes (1.1M photos)", "https://www.news.gatech.edu/news/2014/03/20/face-it-instagram-pictures-faces-are-more-popular")
	srcLing       = src("Ling et al., WebSci 2022: close-up and medium shots matter", "https://arxiv.org/abs/2111.02452")
	srcIGRanking  = src("Instagram ranking explained: low-resolution, watermarked or bordered reels are shown less", "https://about.instagram.com/blog/announcements/instagram-ranking-explained")
	srcIGOriginal = src("Instagram Creators 2026-04-30: rewarding original creators (watermarks, subtitles alone are not enough)", "https://creators.instagram.com/blog/rewarding-original-creators-on-instagram")
	srcTTOriginal = src("TikTok originality policy 2026-09-26: other apps' watermarks", "https://www.tiktok.com/creator-academy/en/article/tiktok-originality-policy")
	srcVerizon    = src("Verizon Media/Publicis 2019 (n=5,616): 69% watch with sound off in public", "https://www.streamingmedia.com/Articles/News/Online-Video-News/80-of-Video-Caption-Users-Arent-Hearing-Impaired-Finds-Verizon-131860.aspx")
	srcGernsb     = src("Gernsbacher 2015: 100+ studies, captions help comprehension", "https://doi.org/10.1177/2372732215602130")
	srcMrHiSum    = src("Mr. HiSum (NeurIPS 2023): Most-replayed data as highlight labels", "https://github.com/MRHiSum/MR.HiSum")
	srcOpus       = src("OpusClip: virality score (hook, flow, value, trend)", "https://help.opus.pro/docs/article/virality-score")
	srcMosseri    = src("Mosseri 2025-01-22: watch time, likes per reach, sends per reach", "https://www.socialmediatoday.com/news/instagram-shares-algorithm-insights-2025/738034/")
)

// rules is the measured rubric. Thresholds that are ViewForge's own design are
// marked in Pass; the rest follow the sources.
var rules = []Rule{
	{ID: "shorts.hook.speech_start", Element: "hook", Label: "Speech starts at once", Impact: "high",
		Pass:    "First word within 0.5 s (partial up to 1.5 s). No speech and no hook text in the first 2 s caps the score at 5.9.",
		Fix:     "Trim the start so the first word comes within half a second; remove the breath, the pause or the intro.",
		Sources: []model.Source{srcCHI2024, srcNielsen, srcEmplifi, srcIGHook, srcTTElements}},
	{ID: "shorts.hook.text_type", Element: "hook", Label: "Hook creates curiosity or stakes", Impact: "high",
		Pass:    "The first 3 s have a forward reference (\"this\", \"why\", \"what happens\"), a bold claim, a number or a conflict. A literal question alone is partial.",
		Fix:     "Start on the sentence that opens a gap (\"Αυτό που έγινε μετά…\", \"Ο λόγος που…\") or on the strongest claim of the clip; move the context after it.",
		Sources: []model.Source{srcKuiken, srcRobertson, srcBerger, srcTTLong}},
	{ID: "shorts.hook.pace_first3", Element: "hook", Label: "The opening is not slower than the rest", Impact: "medium",
		Pass: "Speech rate in the first 3 s at least the clip's average (ViewForge threshold).",
		Fix:  "Start on a lively sentence; slow intros lose the swipe.", Sources: []model.Source{srcGuo}},
	{ID: "shorts.hook.face_first3", Element: "hook", Label: "A face in the first 3 seconds", Impact: "medium",
		Pass: "A face is visible in the opening (when the clip has a speaker).",
		Fix:  "Frame the speaker from the first second (move the crop to the face).", Sources: []model.Source{srcEmplifi}},
	{ID: "shorts.length.hard_max", Element: "length", Label: "It is a Short", Impact: "high",
		Pass: "At most 180 s and vertical (9:16 or 1:1). Otherwise it is not a Short (score 1).",
		Fix:  "Cut it to 3 minutes or less.", Sources: []model.Source{srcYT3min}},
	{ID: "shorts.length.band", Element: "length", Label: "Length for YouTube Shorts", Impact: "medium", Platforms: []string{YouTube},
		Pass: "15-60 s (partial 10-15 s or 60-90 s). YouTube publishes no ideal length; the band follows view data.",
		Fix:  "Tighten the clip to one idea of 15-60 seconds.", Sources: []model.Source{srcQuso, srcYTRanking}},
	{ID: "reels.length.band", Element: "length", Label: "Length for Instagram Reels", Impact: "high", Platforms: []string{Reels},
		Pass: "30-90 s (partial 15-30 s or 90-180 s). Over 180 s is not recommended to new audiences (cap 4.9).",
		Fix:  "Keep the Reels version under 90 seconds.", Sources: []model.Source{srcIGLength, srcSocialIGL}},
	{ID: "tiktok.length.band", Element: "length", Label: "Length for TikTok", Impact: "medium", Platforms: []string{TikTok},
		Pass: "61-180 s (partial 15-60 s): longer TikToks reach more people and over 1 minute can earn Creator Rewards.",
		Fix:  "For TikTok, extend the clip past one minute when the story allows.", Sources: []model.Source{srcBuffer, srcTTRewards}},
	{ID: "shorts.pacing.speech_rate", Element: "pacing", Label: "Lively speech", Impact: "medium",
		Pass: "About 2.6-4.0 words per second (156-240 wpm; partial from 2.0). Greek has longer words, so the Greek band is 15% lower.",
		Fix:  "Remove fillers and pauses, or speed the clip to 1.1x.", Sources: []model.Source{srcGuo, srcRodero}},
	{ID: "shorts.pacing.silence", Element: "pacing", Label: "No dead air", Impact: "medium",
		Pass: "Silence at most 10% and no pause over 0.8 s (partial 20% / 1.5 s; ViewForge threshold).",
		Fix:  "Use \"Tighten silences\" in the editor.", Sources: []model.Source{srcCHI2024}},
	{ID: "shorts.pacing.cuts", Element: "pacing", Label: "Visual change", Impact: "medium",
		Pass: "2-5 cuts, reframes or zooms per 10 s (partial 1-2 or 5-8).",
		Fix:  "Add a punch-in zoom or a reframe every 3-5 seconds.", Sources: []model.Source{srcDost, srcYang}},
	{ID: "shorts.visual.face_coverage", Element: "visual", Label: "The speaker is on screen", Impact: "medium",
		Pass: "A face in at least 60% of the frames (partial 30%). Skipped for screen or b-roll clips.",
		Fix:  "Move the frame to keep the speaker in view.", Sources: []model.Source{srcBakhshi, srcGuo}},
	{ID: "shorts.visual.face_size", Element: "visual", Label: "Close enough", Impact: "medium",
		Pass: "The face is at least 20% of the frame height (partial 10%; ViewForge threshold).",
		Fix:  "Zoom the frame in (close-up or medium shot).", Sources: []model.Source{srcLing}},
	{ID: "shorts.visual.quality", Element: "visual", Label: "Full HD vertical", Impact: "medium",
		Pass: "1080x1920 (partial 720p).",
		Fix:  "Render at 1080x1920 from the best source quality.", Sources: []model.Source{srcIGRanking}},
	{ID: "shorts.visual.fills_screen", Element: "visual", Label: "Fills the screen", Impact: "high", Platforms: []string{Reels, TikTok},
		Pass: "No blurred bars or letterbox (the \"fit\" layout fails on TikTok and Reels).",
		Fix:  "Use the face-tracked 9:16 crop or a split layout instead of fit.", Sources: []model.Source{srcTTFill, srcIGRanking}},
	{ID: "shorts.captions.coverage", Element: "captions", Label: "Captions for sound-off viewers", Impact: "medium",
		Pass: "Captions cover at least 90% of the speech (partial 50%; under 50% caps at 7.9). The clean version has none on purpose.",
		Fix:  "Turn captions on for the posted version; fix misheard Greek words in the editor.", Sources: []model.Source{srcVerizon, srcNielsen, srcGernsb, srcYTGreekCC}},
	{ID: "shorts.audio.loudness", Element: "audio", Label: "Loud and clean audio", Impact: "medium",
		Pass: "-16 to -13 LUFS integrated (partial -20 to -16); under -23 LUFS fails.",
		Fix:  "Normalize the voice to about -14 LUFS.", Sources: []model.Source{srcAES}},
	{ID: "shorts.audio.energy", Element: "audio", Label: "Moderate vocal energy", Impact: "low",
		Pass: "The loudest moments are clearly above the median but not constant shouting (ViewForge threshold).",
		Fix:  "Pick a moment with real emotion; avoid flat or constantly shouted parts.", Sources: []model.Source{srcYang}},
	{ID: "shorts.story.ends_sentence", Element: "story", Label: "Ends on a full sentence", Impact: "high",
		Pass: "The last word closes a sentence with a short pause. Cutting mid-sentence caps the score at 6.9.",
		Fix:  "Move the end to the end of the sentence (the editor snaps to sentence ends).", Sources: []model.Source{srcOpus, srcCHI2024}},
	{ID: "shorts.replay.most_replayed", Element: "replay", Label: "Matches the most replayed moment", Impact: "medium",
		Pass: "The clip covers a \"Most replayed\" peak of the source video (partial: any overlap).",
		Fix:  "Cut around the peak of the Most replayed graph.", Sources: []model.Source{srcYTReplayed, srcMrHiSum}},
	{ID: "shorts.loop.hint", Element: "loop", Label: "Loops back to the start", Impact: "low",
		Pass: "The end connects to the beginning (bonus).",
		Fix:  "End on a line that leads back into the first sentence.", Sources: []model.Source{srcYTViews, srcEmplifi}},
	{ID: "shorts.metadata.title", Element: "metadata", Label: "Strong title", Impact: "low",
		Pass: "The ViewForge title rubric gives at least 7 (partial 5).",
		Fix:  "Rewrite the title with the main keyword and the hook.", Sources: []model.Source{srcYTRanking}},
}

// AIQuestion is one item of the AI review (answered 0, 1 or 2).
type AIQuestion struct {
	ID      string         `json:"id"`
	Text    string         `json:"text"`
	Measure string         `json:"measures"`
	Sources []model.Source `json:"sources"`
}

// AIQuestions is the AI review checklist (transcript + frames).
var AIQuestions = []AIQuestion{
	{"q1", "Does the first sentence create curiosity, stakes or a bold claim that makes a viewer want to see what comes next? (0 no, 1 weak, 2 strong)", "hook strength", []model.Source{srcKuiken, srcBerger}},
	{"q2", "Is the clip understandable without the full video: no unexplained references to earlier parts, people or 'as I said'? (0/1/2)", "standalone context", []model.Source{srcYTRanking}},
	{"q3", "Is there a clear payoff (answer, punchline, reveal or takeaway) before the end? (0/1/2)", "payoff and completion", []model.Source{srcOpus, srcCHI2024}},
	{"q4", "Does the clip stay on one idea or story without detours or dead time? (0/1/2)", "focus", []model.Source{srcDost}},
	{"q5", "Does the clip carry a clear emotion (surprise, humor, awe, outrage, tension) at a moderate, not shouted, intensity? (0/1/2)", "emotion", []model.Source{srcBerger, srcYang}},
	{"q6", "Would a typical Greek viewer plausibly send this to a friend because it is useful, funny, relatable or debatable? (0/1/2)", "shareability", []model.Source{srcMosseri}},
	{"q7", "In the frames, is the speaker's face or the main subject clearly visible, lit and not covered by captions or the app's buttons? (0/1/2)", "visual clarity", []model.Source{srcBakhshi, srcLing}},
	{"q8", "Are on-screen captions present, readable on a phone, and do they match the speech (correct Greek or Greeklish spelling)? (0/1/2; answer 2 for the clean version if the speech is clear)", "captions", []model.Source{srcVerizon}},
	{"q9", "Does the first frame look like a deliberate start, not black, blurred, mid-transition or mid-gesture? (0/1/2)", "opening frame", []model.Source{srcNielsen}},
	{"q10", "Is the clip free of other apps' watermarks, borders, unlicensed music or content that platform rules penalize? (0 no, 2 yes)", "originality", []model.Source{srcIGOriginal, srcTTOriginal, srcYTContent}},
}

// Methodology returns the rules, the AI checklist and the weights.
func Methodology() map[string]any {
	return map[string]any{"rules": rules, "aiQuestions": AIQuestions, "weights": elementWeights, "elements": Elements,
		"blend": "score = 1 + 9·r^1.5 with r = 0.6·measured + 0.4·AI (0.7/0.3 with few frames, measured only without AI)", "version": Version}
}

// Version of the rubric (stored with every score).
const Version = 1
