# Changelog

Each release has a section `## <version> - <date>`. The studio shows the
section in "What's new" after an update, and the GitHub release uses it as
its notes. Add the section before you run `scripts\release.ps1 <version>`.

## 1.16.0 - 2026-12-29

- **The numbers that matter for Shorts** (new): the Performance tab has a switch **Shorts / Videos**. The Shorts view shows "Stayed to watch", engaged views (also as a share of all views) and the average view in time and percent, for the channel and for each Short. It hides the impressions and click-through charts, because they say little about Shorts; they stay in the Videos view. A channel that lives from Shorts opens in the Shorts view.
- **"Stayed to watch" from YouTube Studio**: YouTube shows this number only in Studio, and no API returns it. Click **Update** under the number: ViewForge opens the right table in Studio, you download it and drop the file (.zip or .csv) in the window. ViewForge keeps only the videos of that channel.
- **The page of a Short** shows its engaged views, average view time and "Stayed to watch" in "Real performance", above the retention curve.
- **An audit also refreshes YouTube Analytics** when the channel is connected and its data is more than 3 hours old.
- A new channel no longer shows changes like "+5467945% vs before"; it now says "almost none before".

## 1.15.2 - 2026-11-24

- **Preview card for the private links** (new): when you send the link of a channel analysis page in Instagram, WhatsApp or Messenger, the app now shows a card with the channel name, the thumbnail of the video of the Shorts and a short text ("Cholidou: η ανάλυση του καναλιού σου και 8 Shorts"). Before, the app showed only a long unknown link. The private link of a connected creator shows the channel name and picture. The card holds only public data and is not encrypted; the page itself stays encrypted.
- **Shorts: a score from 6 to 6.9 is "Καλό" (Good)**, not "Μέτριο" (Average). "Μέτριο" is now below 6. This also applies to the Shorts on the analysis pages and to ratings that were saved before.

## 1.15.1 - 2026-11-23

- **Open a video by link, from every page** (new): the top bar has a button **Open a video by link**. Paste the link of an unlisted, private or public video and ViewForge opens it in the video optimizer. You can also paste a video link into the search (Ctrl+K), or press Ctrl+V with a video link anywhere on a page, and ViewForge offers to open it.
- **YouTube Studio links work**: the link from the address bar of YouTube Studio (studio.youtube.com/video/…/edit) was not understood before. A link inside other text ("my new video: https://youtu.be/…") also works now. The window shows at once when the pasted text holds a video.
- **New uploads show sooner in "From my connected channels"**: YouTube can add a new upload to the channel's upload list hours later. ViewForge now also asks YouTube's search for the channel's newest videos (unlisted and private ones too), and shows the newest first.
- **"Sign in again" in Settings → Publishing**: when Google no longer accepts the saved sign-in of a channel, the channel shows a **Sign in again** button, not "Can publish". Before, an expired channel looked connected, but ViewForge could not read or publish its videos.

## 1.15.0 - 2026-11-19

- **The Shorts play for real on the analysis page**: each Short on the page now has a normal video player, with sound, pause, volume and full screen. Before, the page showed short moving pictures with no sound and no controls. ViewForge makes a 720p copy of each Short (about 5-8 MB) and uploads it next to the page, encrypted with the key of the page, so the online service still cannot see it. A video downloads only when the creator taps it, so the page opens as fast as before.
- The online service was updated for this (it now keeps the encrypted videos, and deletes them with the page). Pages made with older versions still open.
- A page takes about 1-2 minutes longer, for the copies and the upload.

## 1.14.4 - 2026-11-19

- **The analysis page no longer loses its examples when the AI adds text after its answer**: sometimes the AI writes a comma, a second block or a note after the answer. ViewForge then refused the whole answer, and the page had no title examples and no before and after section. ViewForge now reads the first full answer and ignores the rest.

## 1.14.3 - 2026-11-19

- **Before and after shows the full work on every video**: before, only the first video got a new description and tags; the other videos got only a new title, so their rating moved very little (for example 6,1 → 6,2). Now the AI also writes a description and tags for each video in the section, and ViewForge adds the official links of the channel to every description. The page shows the change of each part: title, description, tags and links.

## 1.14.2 - 2026-11-19

- **"Where the video can lose viewers" is now a choice, off by default**: the first page for a new creator no longer has the detailed analysis of one video with its times. Turn on the new switch in the creation dialog of the page to add it, for example for creators who already work with you. The switch stays as you set it for the next pages.

## 1.14.1 - 2026-11-19

- **The previews of the Shorts now move on the online page**: the private link only allows pictures, so the small videos did not play there (only their first picture showed). The previews are now short moving pictures (animated WebP, about 80 KB each). They play on every phone, also in battery-saver mode, and in the studio.

## 1.14.0 - 2026-11-19

- **The analysis page shows the work** (new): the private page for a creator now has, right after the numbers, a section **Before and after**: the videos of the channel with their rating 1-10 now and with our proposal (title, description, tags), with rings, the change in points and the rating of each element. The ratings come from the same engine as the studio.
- **The Shorts on the analysis page** (new): after the ratings, the page shows the Shorts that we made, with a small preview video, the rating of each Short and the trailer first. The pictures and the small videos are inside the page, so it stays private and works on a phone. If the page would be too large for the online pages (2 MB), the small videos are removed and the pictures stay.
- **Download button**: in the creation dialog of the page, paste a Google Drive, Dropbox or WeTransfer link. The page then has a button **Download all the Shorts**. You can also choose which clip job to show, or none.
- Pages made for many creators at once use the newest Shorts of each creator.

## 1.13.0 - 2026-11-19

- **Trailer of the Shorts** (new): on each finished clip job, click **Make a trailer**. ViewForge joins the strongest opening of each Short into one short video, the most viral first. Each cut ends where a word ends, and each joint has a short sound fade. The trailer shows in a player on the same screen, and you can download it as MP4. It works for Shorts of the built-in clip engine.

## 1.12.3 - 2026-11-18

- **Titles of Shorts no longer stay English without a message**: when the AI that writes the titles failed (for example the free quota of Gemini was used), the clips kept the English titles of the engine, and nobody saw it. Now the next ready AI tries, and if all fail, the job says how many clips have no new title and why.
- **Write the titles again**: a new call `POST /api/clips/jobs/{id}/metadata` writes the titles, descriptions and tags again for a finished clip job.

## 1.12.2 - 2026-11-18

- **The invite message helps the creator find the channel**: a new step says to click the account of the channel in Google's list "Choose an account or a brand account", and that the name in the list can be the name of the owner. It also explains the "Google hasn't verified this app" screen (Advanced, then Continue).
- The "Paste a code" box says that the code must be pasted in the studio that made the invite.

## 1.12.1 - 2026-11-18

- **Titles of Shorts are Greek again**: the new rule of 1.12.0 made some titles English. Now a title is in the creator's language, and keeps the English words as spoken.
- **Typed names**: a name in "Names in the video" is always written the way you typed it ("kuki" becomes "Kuki"), and a word that the name broke ("kukido") gets its correct spelling (cookie dough).
- A video that was corrected with 1.12.0 gets these rules at its next Shorts job.

## 1.12.0 - 2026-11-18

- **English words and names in Greek captions**: the speech recognition wrote every word with Greek letters («σίναμον ρολ», «σνίκερς»). Now the AI finds the English words, the products and the names of shops and brands, and the captions write them correctly (cinnamon roll, Snickers, Biscoff, cookie dough). A correction counts only when it sounds like the spoken word, and usual Greek loan words (καφές, πίτσα, μπέργκερ) stay in Greek.
- **Names in the video**: type the names of shops, brands or people in the Shorts form, for example Kuki. The speech recognition and the captions spell them like that. Until now the built-in engine did not use this field.
- **Titles of Shorts keep the words**: a Greek title no longer translates "cookies" into "κουλουράκια".
- The corrected words are kept with the video, so the clip editor and a new render use them too.

## 1.11.1 - 2026-11-18

- **Claude Code sign-in**: when the login of Claude Code expires, ViewForge now marks it in AI Hub and says what to do: open a terminal, run `claude auth login`, then try again.
- **A clear message when ViewForge is not running**: the page now says "ViewForge does not answer" in place of "Failed to fetch".
- **A log file**: ViewForge writes its log to `data/logs/viewforge.log`, also the reason when it stops and the report of a crash. So a stop can be explained afterwards.

## 1.11.0 - 2026-11-05

- **Examples from the real video**: the channel analysis page now reads the public captions of the newest video. The example description names what the creator really does in the video, in the creator's own style, and its chapters have the real times of the video. ViewForge removes every chapter time that the video does not have. If a video has no captions, the example has no chapters.
- **Where the video can lose viewers** (new section on the page): 2 to 4 moments of the newest video, on a timeline, each with the time, what happens there, why viewers can leave, and what to change in the next video. It comes from the words of the video and from facts that ViewForge measures, for example a long part without speech. The exact points come after the creator connects the channel.
- The brands section is no longer on the page.

## 1.10.0 - 2026-11-05

- **Channel analysis page** (new): a page with charts for a lead, made from public data, to send with the pitch. It shows the numbers, a chart of the views of the latest videos, the score, what we found (each point with its number), the best and the weakest videos, examples of better titles, a description and tags written by the AI, the correct channel links, the brands that fit, what connecting adds, and your offer. Greek or English. It works on a phone and as a PDF.
- **Send it** as a private link (it works for 7 days), as an HTML file or as a PDF. Make it in the lead window (new tab **Analysis page**), in **Sponsors → Other channels**, or for many leads at once: select them in the Leads table and click **Analysis pages**.
- **Broken channel links**: the page finds a link that shows the wrong icon, for example a TikTok link copied inside Instagram, or a link that opens a dead page, for example an Instagram profile card. It gives the correct address.
- If the last check of the videos is older than 14 days, ViewForge checks them again before it makes the page.
- Choose the AI of the examples in AI Hub → Routing (**Channel analysis page**).

## 1.9.0 - 2026-11-05

- **Find sponsors** (new tab on the Sponsors page): Greek and international brands that work with Greek creators, each with its proof. YouTube comes first. TikTok and Instagram can come later on the same list.
- **Search YouTube now**: ViewForge reads the public videos of about 150 Greek channels and finds declared partnerships, for example "σε συνεργασία με", "#ad" or a discount code. It also searches YouTube for each brand on the list. The AI reads the descriptions and removes a creator's own shop and other false results.
- **191 brands from web research**: each brand has a public page that names it, and a label for the strength of the proof: a deal in a video, a campaign on the web, a client logo only, or weak proof. The proof shows who works with creators. It does not show how much they pay.
- **Categories**: 21 categories, for example gaming, tech, food, beauty, finance, telecom, health and entertainment. You can filter by category, by proof and by contact status, and you can change the category of a brand.
- **Match with each channel**: a score from 0 to 100 from the real numbers of that channel: topic, gender, age, size and views, and country. Each point has a reason that you can read. Each channel stays on its own. Set the topic of the channel on the **Your channels** tab for a better match.
- **Other channels** (new tab): choose any channel, also one that is not connected yet, or paste a YouTube link. ViewForge finds the brands that fit it from its public numbers, and writes a message in Greek or English that you can send to the creator. It gives the creator a reason to say yes. It promises no deal. A pitch to a brand starts only after the channel connects and the creator agrees.
- **Betting and alcohol**: these brands show a warning. If 5% or more of the audience are under 18, the match says "Not suitable".
- **Contact work**: keep a status and notes for each brand, look for a public e-mail address on its website, and start a pitch with the name of the brand already filled in.
- **Correct descriptions**: when YouTube blocked a read of a video, the audit saved the video with no description. ViewForge now gets the description in another way, with its real links.

## 1.8.1 - 2026-11-03

- A failed call to YouTube no longer hides data on the creator page for an hour. The page reads the live streams and the audience again at the next update.

## 1.8.0 - 2026-11-03

- **Sponsors** (new page in the sidebar): each connected channel with its real numbers, the latest views first: average and median views of the latest 10 videos, the trend, subscribers, views, CTR, average view, engagement, age, gender and country. Each channel stays on its own, because YouTube's rules forbid combining channels.
- **AI sponsor pitch**: write the brand and what it sells, and the AI writes the e-mail, the reasons that it fits, what the creator should say and what you must check. It uses only the real numbers. With your price for 1,000 views, it calculates the price from the average views. Without a price, it writes [PRICE].
- **Where the sponsorship goes in the video**: ViewForge measures the audience at each moment of the latest videos, at minutes 1 and 2 and from 5% to 90% of the video, for example "at 25% of the video, 62% still watch, about 3,000 viewers". The AI chooses the moment from these numbers and writes the read for the creator.
- **The creator's OK first**: a pitch starts only after you turn on **The creator agreed**. The privacy page explains it.
- **Paid views are clear**: if many views came from ads, the page warns you, and the pitch does not sell them as organic views.
- Choose the model of the pitch in AI Hub → Routing.

## 1.7.0 - 2026-11-03

The creator page is much richer, on the private link and in the file.

- **Every alert shows its number**: for example "Low CTR, CTR 0.5%, usually 1.8%, 749 impressions". The monthly report and the Needs attention page show the number too.
- **All videos, with categories**: the Videos tab now lists every upload, with Long videos, Shorts and Live. Live streams are new here.
- **Sort as you want**: most or fewest views, total views, highest or lowest CTR, highest or lowest score, newest or oldest.
- **More for each video**: total views, impressions, CTR, average %, average length, watch hours, likes, comments, shares, new subscribers, date, length, the score of each part, and the retention review if you made one.
- **Main page**: choose 7, 28 or 90 days. It shows views, impressions, CTR, watch hours, average view, average %, net subscribers, likes, comments and shares, each against the days before, with charts for views and CTR.
- **Where the views come from**: Long videos, Shorts, Live and Posts, with real YouTube numbers.
- **Highest and lowest**: the 3 highest and 3 lowest videos by views, CTR and score, on the main page.
- **Best thumbnails**: the 6 best by CTR and the 6 best by views, with advice to keep the next thumbnails consistent with them. The advice comes from this channel's own thumbnails, for example "5 of the top 6 show a face (the others: 30%)".
- **Audience tab (new)**: how viewers find the channel, age, gender, countries, devices, and subscribers against others.
- **Correct totals**: views, watch hours, likes and subscribers now come from the whole channel, so live streams count and the numbers agree with YouTube Studio. This also applies to the Performance tab, the monthly report and the media kit. Impressions and CTR still come from the videos that ViewForge knows.

## 1.6.2 - 2026-11-03

- **The private link updates after a video check.** Before, a check did not upload the page, so the creator saw old numbers until the next daily update. Now the page updates when a check ends, when a sync ends and after each publish. It updates within 20 minutes after a scheduled check.
- **A check can read up to 500 uploads** (the limit was 200, without a message). Choose 350 or 500 in the audit dialog.
- **New videos get their whole history.** A video that ViewForge reads for the first time now gets 120 days of YouTube Analytics data, not one week. The sync starts by itself after a check that finds such videos.
- The page shows the time of its last update at the top, and the Videos tab shows up to 100 videos.

## 1.6.1 - 2026-11-03

- **Connect a second PC with one code**: Settings → Publishing → Private links for creators → **Copy setup code for another PC**. Your partner pastes the code on their PC and clicks **Connect**. Each PC then makes links for the channels connected on that PC.

## 1.6.0 - 2026-11-03

- **New name: ViewForge.** Kleos Studio is now ViewForge, with a new logo. Your data, your settings and the updates continue as before.
- **Private link for each creator** (creator → Performance → Reports → Private link for the creator): the creator app online. The creator opens the link on any phone or PC, and adds it to the Home Screen so that it opens like an app. **Copy message for the creator** gives a ready text with the steps.
  - The page updates every day while your PC is on, and right after each publish. When your PC is off, the link still shows the last numbers for up to 7 days.
  - ViewForge encrypts the page before it leaves your PC. The key is only in the link, so the online service cannot read the page. Your tokens never leave your PC.
  - **Cancel the link** stops the old address at once. The online copy also goes when you disconnect the channel or when the channel's Google sign-in ends.
  - **Each channel has its own link.** See and copy all of them in Settings → Publishing → Private links for creators, or use the **Private link** button on the creator page.
  - Tell your creators first: the privacy page now explains it.
- **Invites:** an open invite now keeps **Copy link** and **Copy message** in Settings → Publishing, so you can send it again at any time.

- **Best thumbnails by CTR**: the thumbnails with the highest real click-through rate, with at least 200 impressions (100 in the studio). You find them on the creator's Performance tab, in the creator app and in the monthly report. Shorts are not counted.

## 1.5.0 - 2026-11-03

- **Creator app** (creator → Performance → Reports): one page for the creator that looks like an app on a phone and on a PC. It has four tabs: **Home** (views, CTR and watch time of the last 28 days against the 28 days before, a chart, the ViewForge score), **Alerts** (CTR alerts and each change that you published, for example "We changed: Description", with its result), **Changes** (the text before and after, with CTR and views before and after) and **Videos**. It follows the agreement: an alert outside the agreement stays inside the agency. Open it, or use **Download the creator app to send** and send the file with Viber or e-mail. This is a file, so it does not update itself and it sends no phone notifications.
- **Old videos to revive** (Needs attention → Old videos): videos at least 60 days old, with at least 500 impressions in 28 days and a CTR at most 85% of the channel's usual CTR. The largest possible win comes first, with an estimate of the extra clicks. The action follows the agreement: **New title and thumbnail**, or a ready message for the creator. A video with a new title or thumbnail in the last 28 days is skipped, because that change is still measured.
- **Monthly results report** (creator → Performance → Reports): what you changed, with CTR and views before and after each change, the verdict, the most viewed videos and what comes next. Greek for Greek channels. It shows bad results too, and it says that CTR and views also depend on other things.
- **Media kit for sponsors** (creator → Performance → Reports, Greek or English): subscribers, views, average views per video and per Short, CTR, average view, engagement, and the age, gender and country of the viewers, all from the channel's own data. Give it to a sponsor only with the creator's OK.
- **Where viewers leave** (video page, connected channels): the retention curve, the opening, and the moments where viewers leave or rewatch, each with a link to that second of the video.
- **Retention review with AI**: ViewForge reads the captions at those moments and says what probably happens there and what to change in the next video. **Copy for the creator** gives a ready text. AI Hub → Routing: choose its model.
  - This review sends the retention facts of that one video and the words at those moments to your AI, so tell your creators. The privacy page now says this. A channel that does not want it: do not start the review.
- **PDF export** with Edge or Chrome of your computer. Without one, the print dialog opens.
- **Make Shorts** (video page): opens the Shorts form with that video selected.

## 1.4.0 - 2026-10-31

- **Needs attention** (new page, at the top of the sidebar, with a counter): all CTR alerts and A/B test ideas of your connected channels in one list, with one-click actions.
  - **CTR dropped**: a thumbnail whose click-through rate in the last 7 days fell to at most 70% of its previous 4 weeks.
  - **Low CTR**: a thumbnail at most 70% of the channel's usual CTR.
  - **A/B test idea**: many impressions (1,000+ in 7 days) and a CTR at least 10% below the channel's usual CTR: a good video for YouTube's Test & compare.
  - Alerts need at least 300 impressions in 7 days, so small numbers give no false alarms. Each channel is compared only with itself. Shorts are skipped.
  - **Done** checks the video again after 14 days; **Dismiss** hides it for 30 days.
- **Agreement per creator** (creator page → the agreement button): what your agency may change. Presets: tags only; tags + description; tags + description + thumbnail CTR info; tags + description + thumbnail; everything. Or choose the fields yourself.
  - ViewForge refuses to publish a field outside the agreement, and the 1-click check moves only the allowed fields.
  - The alert action follows it: **Improve the thumbnail** and **Prepare an A/B test** when you may change thumbnails, or a ready **message for the creator** with the CTR numbers (Greek or English) when the creator changes them.
- **Tag search ranks** (video → Tags): the position of the video in the YouTube search for each of its first 5 tags, with the change since the last check. Connected channels are checked every day (the 10 newest videos); **Check now** checks one video at once.

## 1.3.8 - 2026-10-31

- **1-click check** (video page → AI co-pilot, at the top): one click gives 3 titles and 3 complete descriptions (with the correct links) and a tag set, each scored with the rubric. Select one title and one description, then click **Use selected**, and publish with the bar at the bottom.
- **ViewForge learns your taste**: every title and description that you publish or mark as applied from an AI answer is a pick, and the other options are what you passed over. ViewForge adds your picks to the AI prompts (titles, description, full, 1-click check), and it pre-selects the option most like your usual pick ("Your usual pick"). With few picks for a channel, it also uses your picks on other channels.
- **Select the starting image** in **Improve with AI**: your uploads of this session, the live thumbnail or a generated image. Before, ViewForge could start from the last generated image instead of your upload.
- An old saved image model that no longer exists (GPT Image 1, DALL-E) now uses the current default, GPT Image 2.5.
- AI Hub → Routing: choose the default model of the 1-click check.

## 1.3.7 - 2026-10-31

- **Improve with AI keeps your picture** (new default mode **Keep my image (colors + text)**):
  - The generator keeps every person, face, object, the layout and the background exactly as they are. It only corrects the colors, contrast, brightness and sharpness where it helps, and adds your text over a calm area, never over a face.
  - ViewForge reads what the video is from its title and fills in the text: for example **HIGHLIGHTS** for a highlights video. Other labels: BEST MOMENTS, TOP 10, REVIEW, HOW TO, REACTION, CHALLENGE, FINAL.
  - **Ask the AI what to change** suggests only light color fixes in this mode, and a bold label that says what the video is.
  - GPT Image 1 keeps faces and details closer with high input fidelity. Codex edits the image instead of creating a new one.
- **Redesign from my image** is the old behavior, for a new design based on your picture.

## 1.3.6 - 2026-10-31

- **Improve your own image with AI** (video → Thumbnail → Test your own image → **Improve with AI**):
  - The image generator starts from your image (or from a generated one), keeps the subject and the layout, and makes it more click-worthy.
  - **Ask the AI what to change**: a vision model reviews *your* image, not the live thumbnail, and fills in the edit, the text and the text style.
  - Add 1-4 words of text with the AI suggestions as one-click chips.
- **The thumbnail is always the current one:**
  - After you publish a thumbnail, ViewForge shows it, measures it and scores it again at once. Before, it kept the old picture, because YouTube delivers the old image for up to 2 hours.
  - When you change a thumbnail in YouTube Studio, a re-audit, "Refresh from YouTube" or an AI request now detects it and uses the new picture. Before, ViewForge kept the old picture for up to 24 hours.
  - The thumbnail on the video page changes at once. You do not need to open the video again.
- After you publish a new title, description or tags, the video page shows them and the new score at once. This also works for unlisted and private videos.

## 1.3.5 - 2026-10-30

- **Invite a creator** (Settings → Publishing): creators connect their channel from their own phone or PC.
  - ViewForge writes a short message with a link, in Greek or English. Send it with Viber, WhatsApp or e-mail.
  - The creator opens the link, signs in with Google, selects the channel and allows access. The page shows a code, and the creator sends it back. Paste it with **Paste a code**.
  - The code is safe to send by chat: it works only together with a secret that stays in your ViewForge.
  - Open invites show under the connected channels. You can cancel them there.
- New public pages for the Google app: a home page and a privacy policy (grmortis-create.github.io/kleos-studio-site). Settings → Publishing shows what to fill in on the Google Branding page so that you can publish the app.

## 1.3.4 - 2026-10-30

- **Update fix**: an update no longer fails with "cannot replace the program … Access is denied". When an old copy of ViewForge still uses the old program file, the update moves the program to a free name, and ViewForge deletes the old files later.
- **One studio per data folder**: a second start (for example a second double-click) now opens the running studio in the browser. Before, it started a second copy that kept the old program file in use.
- **Automatic updates no longer wait for hours**: when a job runs (for example a scheduled audit), ViewForge tries again after 3 minutes, not after one hour. After a failed install, it tries again after 15 minutes.

## 1.3.3 - 2026-10-30

- **Text in the image** (Thumbnail lab → Generate candidates):
  - Type 1-4 words. The generator writes them into the thumbnail, big and bold, in the style that you select. ViewForge gives the exact text and style to GPT Image, Codex or Nano Banana.
  - **AI art direction** now finds the type of video (highlights, tutorial, review, reaction ...) and designs for it. It suggests 4 texts from the title, the description and the current thumbnail, with a reason for each, and a text style. For example, highlights get heavy bold italic text with a thick outline and a glow.
  - One click puts a suggested text into the generator. "Use this prompt and text" fills in both.
- Every image request now asks for a thumbnail that viewers want to click: one clear subject, strong emotion or result, bold contrast, true to the video.
- "Reuse this prompt" in the results also restores the text and its style.

## 1.3.2 - 2026-10-30

- **Codex image generator**: make thumbnails with the image tool of the Codex CLI and your ChatGPT plan. No API key and no cost per image.
  - Install the Codex CLI (`npm i -g @openai/codex`) and run `codex login` one time on the PC. Then select **Codex image (ChatGPT plan)** in the Thumbnail lab.
  - Codex makes one image at a time, about 1-2 minutes each. It can use the current thumbnail as a reference.
  - AI Hub → Image & video shows its status. ViewForge tells you when Codex is not installed or not signed in.

## 1.3.1 - 2026-10-30

- **Fix a video before it goes public** (Creators → **Fix before publishing**, or Ctrl+K):
  - Paste the link of an unlisted video. ViewForge opens it in the optimizer and scores the title, thumbnail, description, tags and links. No sign-in is needed for this.
  - With a connected channel, the **From my connected channels** tab lists its unlisted, private and scheduled uploads.
  - Publish the fixes while the video is still unlisted, then use **Make public**: public now, or schedule a date and time. ViewForge keeps the other settings of the video (embedding, license, made for kids).
- The optimizer shows an **Unlisted**, **Private** or **Scheduled** badge on videos that are not public yet.

## 1.3.0 - 2026-10-29

- **Shorts editor** (Shorts clips → a Short → **Edit**):
  - Edit by text: cut words in the transcript, remove all filler words, tighten silences.
  - Move and zoom the 9:16 frame with keyframes; Single, Split (two speakers) and Fit layouts; face boxes; "Track faces" and "Use suggested".
  - Captions: 13 styles, position, size, words per line, uppercase, highlight color. Fix any misheard word with a double-click. Title card and hook text.
  - Speed 0.75–1.5x, a live 9:16 preview with the safe zones of YouTube, TikTok and Reels, a timeline with filmstrip, waveform, cuts, sentence ends and keyframes.
  - A fast preview render in seconds, final renders as versions, A/B compare, undo/redo (200 steps), drafts kept after a reload, keyboard shortcuts.
- **Viral score for every Short** (1-10 for YouTube Shorts, Reels and TikTok): 22 researched rules on the hook, length, pacing, picture, captions, sound, story, Most-replayed moments and loops, with a fix and sources for each, plus an optional AI review of the transcript and four frames. One-click "Fix it" in the editor.
- **Clean version and caption files**: every Short now also comes without any text, plus SRT and VTT captions.
- **Send to the creator**: one ZIP with all Shorts (captioned and clean MP4, captions, title and description) and an offline page in Greek or English.
- **Better cuts**: clips never start or end in the middle of a word, the first word starts within 0.6 s, and overlapping clips are merged.
- Greek title cards and captions now show Greek letters correctly.
- The engine updates itself to 1.1.0 with this release (no new download).

## 1.2.3 - 2026-10-29

- Shorts page fix: clips of the built-in clip engine now play and download correctly. Before, the page could show another clip with the same number or nothing.

## 1.2.2 - 2026-10-29

- **Groq fix**: ViewForge tasks now fit Groq's free plan (8,000 tokens per minute per model). Before, long tasks such as the full rewrite were refused.
- GPT-OSS on Groq thinks at "low" effort by default, so the answer is not cut off. Set another level with the `effort` setting of the Groq card.

## 1.2.1 - 2026-10-28

- **Free AI providers** in the AI hub, next to Claude, DeepSeek and the others:
  - **Groq**: free plan without a card. GPT-OSS 120B / 20B and Qwen 3.8 (reads images); 1,000 requests a day per model. Prompts are not kept by default.
  - **Cloudflare Workers AI**: free daily allowance. Cloudflare does not train on prompts and keeps no data. Put your account id into the base URL.
  - **Mistral**: free mode, European provider. Turn off "Anonymous improvement data" before you send client data.
- A **Free tier** label on each provider that has one, with its limits.
- Gemini: note that Google allows only paid keys for apps used by people in the EEA.

## 1.2.0 - 2026-10-28

- **Real YouTube data**: for a channel that its owner connects in **Settings → Publishing**, ViewForge reads impressions, click-through rate, views, watch time, average view % and subscribers every day (YouTube Analytics and Reporting APIs).
- New **Performance** tab on each creator page: the real numbers with charts, ViewForge thumbnail score against real click-through rate, and a table per video.
- **Results of applied changes**: every new title, thumbnail, description or tags is measured after 7 and 28 days against the days before it. The verdict is "Improved", "Worse" or "No clear change", and it needs a 95% significant difference.
- A **Real performance** card in the video optimizer.
- **Instagram & TikTok** tab on each creator page: a researched 1-10 rubric for the profile, bio, links, captions, hashtags, format, posting rhythm, engagement and cross-platform consistency. Each fix shows its official source.
- Four ways to get the data: connect the account (Instagram Login, TikTok Login Kit), look up public Instagram Business and Creator profiles, import the creator's data export, or enter it by hand.
- AI rewrites of the bio and of captions, re-scored by the rubric before you see them.
- **Settings → Instagram & TikTok** with the setup steps for the developer apps. The Methodology page lists the new rules.
- Google sign-in now also asks for the analytics permission. Channels connected before must connect again one time.

## 1.1.0 - 2026-10-28

- **Built-in clip engine**: ViewForge now makes Shorts by itself. Open **Shorts clips** (or **Settings → Services**) and click **Install the clip engine**. The install is one time, about 1.5–2 GB, and takes a few minutes.
- The engine downloads a long video, writes a transcript, lets your AI from the AI hub pick the strongest moments, frames faces for 9:16 and burns in captions.
- No extra AI keys: the engine uses the providers of the AI hub (also the Claude, Codex and Gemini CLIs). Set the model in **AI hub → Routing → Clip planner**.
- Optional NVIDIA GPU support for faster speech recognition.
- The engine comes with every ViewForge update and starts and stops with ViewForge.
- **Settings → Services → Which clip engine makes the Shorts**: Auto, Built-in or External. Clips you made with YouTube Automation Studio stay available.
- Clips from long videos now show their real start time in the video.

## 1.0.3 - 2026-10-28

- **What's new**: after an update, the studio shows this list of changes one time.
- **Version in the sidebar**: click it to open "What's new" again.
- **Reload prompt**: an open browser tab shows "Reload" when the studio was updated in the background.
- **Activity log**: automatic updates are written to the activity feed ("Updated ViewForge automatically").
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

- First release of ViewForge: audits with 1-10 scores for titles, thumbnails, descriptions, tags and links.
- Creator profiles, Greek Radar, leads, AI hub (API and CLI), arena, client briefs, creative lab and Shorts clips.
