package api

import (
	"net/http"
	"strings"
)

const (
	public = ""
	viewer = "viewer"
	editor = "editor"
	admin  = "admin"
)

func (s *Server) routes() {
	h := s.handle

	// health & auth
	h("GET /api/health", public, s.health)
	h("GET /api/auth/me", public, s.me)
	h("POST /api/auth/login", public, s.login)
	h("POST /api/auth/logout", public, s.logout)
	h("GET /api/team/users", viewer, s.listUsers)
	h("POST /api/team/users", admin, s.createUser)
	h("PATCH /api/team/users/{id}", admin, s.updateUser)
	h("DELETE /api/team/users/{id}", admin, s.deleteUser)
	h("GET /api/tokens", admin, s.listTokens)
	h("POST /api/tokens", admin, s.createToken)
	h("DELETE /api/tokens/{id}", admin, s.deleteToken)

	// overview
	h("GET /api/dashboard", viewer, s.dashboard)
	h("GET /api/activity", viewer, s.listActivity)
	h("GET /api/events", viewer, s.events)
	h("GET /api/jobs", viewer, s.listJobs)
	h("GET /api/jobs/{id}", viewer, s.getJob)
	h("POST /api/jobs/{id}/cancel", editor, s.cancelJob)
	h("GET /api/search", viewer, s.search)

	// creators
	h("GET /api/creators", viewer, s.listCreators)
	h("POST /api/creators", editor, s.addCreator)
	h("POST /api/creators/bulk", editor, s.bulkCreators)
	h("GET /api/creators/{id}", viewer, s.getCreator)
	h("PATCH /api/creators/{id}", editor, s.patchCreator)
	h("DELETE /api/creators/{id}", editor, s.deleteCreator)
	h("POST /api/creators/{id}/audit", editor, s.auditCreator)
	h("POST /api/creators/{id}/rescore", editor, s.rescoreCreator)
	h("GET /api/creators/{id}/videos", viewer, s.creatorVideos)
	h("GET /api/creators/{id}/history", viewer, s.creatorHistory)
	h("GET /api/creators/{id}/keywords", viewer, s.creatorKeywords)
	h("GET /api/creators/{id}/links", viewer, s.creatorLinks)
	h("POST /api/creators/{id}/links/fix-preview", viewer, s.fixLinksPreview)
	h("POST /api/creators/{id}/links/check", editor, s.checkLinks)
	h("GET /api/creators/{id}/suggestions", viewer, s.creatorSuggestions)
	h("GET /api/creators/{id}/changes", viewer, s.creatorChanges)
	h("GET /api/creators/{id}/report", viewer, s.creatorReport)
	h("GET /api/creators/{id}/results", viewer, s.creatorResults)
	h("GET /api/creators/{id}/media-kit", viewer, s.creatorMediaKit)
	h("GET /api/creators/{id}/app", viewer, s.creatorApp)
	h("GET /api/creators/{id}/link", editor, s.creatorLink)
	h("POST /api/creators/{id}/link", editor, s.publishCreatorLink)
	h("DELETE /api/creators/{id}/link", editor, s.deleteCreatorLink)
	h("GET /api/links", editor, s.channelLinks)
	h("GET /api/sponsors", editor, s.sponsorChannels)
	h("GET /api/creators/{id}/sponsor-preview", editor, s.sponsorPreview)
	h("GET /api/creators/{id}/pitch-pages", viewer, s.listPitchPages)
	h("POST /api/creators/{id}/pitch-page", editor, s.createPitchPage)
	h("POST /api/pitch-pages/bulk", editor, s.bulkPitchPages)
	h("GET /api/pitch-pages/{id}/view", viewer, s.viewPitchPage)
	h("DELETE /api/pitch-pages/{id}", editor, s.deletePitchPage)
	h("GET /api/brands", editor, s.listBrands)
	h("POST /api/brands", editor, s.addBrand)
	h("POST /api/brands/scan", editor, s.scanBrands)
	h("PATCH /api/brands/{id}", editor, s.patchBrand)
	h("DELETE /api/brands/{id}", editor, s.deleteBrand)
	h("POST /api/brands/{id}/contact", editor, s.findBrandContact)
	h("GET /api/creators/{id}/sponsor-pitches", editor, s.sponsorPitches)
	h("POST /api/creators/{id}/sponsor-pitch", editor, s.createSponsorPitch)
	h("DELETE /api/sponsor-pitches/{id}", editor, s.deleteSponsorPitch)
	h("POST /api/cloud/check", admin, s.cloudCheck)
	h("GET /api/cloud/setup-code", admin, s.cloudSetupCode)
	h("POST /api/cloud/setup", admin, s.cloudSetup)
	h("GET /api/creators/{id}/briefs", viewer, s.listBriefs)
	h("POST /api/creators/{id}/briefs", editor, s.createBrief)
	h("GET /api/briefs/{id}", viewer, s.getBrief)
	h("DELETE /api/briefs/{id}", editor, s.deleteBrief)
	h("GET /api/briefs/{id}/view", viewer, s.viewBrief)
	h("POST /api/briefs/{id}/relink", editor, s.relinkBrief)

	// videos & scoring
	h("GET /api/videos/{id}", viewer, s.getVideo)
	h("POST /api/videos/{id}/refresh", editor, s.refreshVideo)
	h("POST /api/videos/{id}/thumb-review", editor, s.reviewVideo)
	h("POST /api/creators/{id}/thumb-review", editor, s.reviewCreator)
	h("GET /api/videos/{id}/thumbnail", viewer, s.videoThumbnail)
	h("GET /api/videos/{id}/benchmark", viewer, s.videoBenchmark)
	h("POST /api/benchmark/rebuild", admin, s.rebuildBenchmark)
	h("POST /api/videos/{id}/publish", editor, s.publishVideo)
	h("POST /api/videos/{id}/visibility", editor, s.setVisibility)
	h("POST /api/videos/import", editor, s.importVideo)
	h("GET /api/youtube/drafts", viewer, s.youtubeDrafts)
	h("POST /api/videos/{id}/changes", editor, s.recordChange)
	h("POST /api/score/preview", viewer, s.scorePreview)
	h("POST /api/score/image", viewer, s.scoreImage)
	h("POST /api/media/upload", editor, s.uploadMedia)
	h("GET /api/methodology", viewer, s.methodology)

	// suggestions
	h("GET /api/suggestions", viewer, s.listSuggestions)
	h("POST /api/suggestions", editor, s.createSuggestion)
	h("PATCH /api/suggestions/{id}", editor, s.patchSuggestion)
	h("DELETE /api/suggestions/{id}", editor, s.deleteSuggestion)
	h("POST /api/suggestions/{id}/apply", editor, s.applySuggestion)

	// AI
	h("GET /api/ai/providers", viewer, s.aiProviders)
	h("PUT /api/ai/providers/{id}", admin, s.aiConfigure)
	h("GET /api/ai/taste", viewer, s.aiTaste)
	h("GET /api/alerts", viewer, s.alerts)
	h("POST /api/alerts/status", editor, s.alertStatus)
	h("GET /api/videos/{id}/tag-ranks", viewer, s.videoTagRanks)
	h("POST /api/videos/{id}/tag-ranks", editor, s.checkVideoTagRanks)
	h("POST /api/ai/providers/{id}/test", editor, s.aiTest)
	h("GET /api/ai/providers/{id}/models", viewer, s.aiModels)
	h("POST /api/ai/detect", editor, s.aiDetect)
	h("POST /api/ai/generate", editor, s.aiGenerate)
	h("POST /api/ai/chat", editor, s.aiChat)
	h("GET /api/ai/usage", viewer, s.aiUsage)
	h("GET /api/ai/arena", viewer, s.aiArena)

	// creative: images, ComfyUI, clips
	h("POST /api/creative/images", editor, s.generateImages)
	h("GET /api/comfy/status", viewer, s.comfyStatus)
	h("GET /api/comfy/workflows", viewer, s.comfyWorkflows)
	h("POST /api/comfy/workflows", editor, s.comfySaveWorkflow)
	h("DELETE /api/comfy/workflows/{id}", editor, s.comfyDeleteWorkflow)
	h("POST /api/comfy/run", editor, s.comfyRun)
	h("GET /api/clips/status", viewer, s.clipsStatus)
	h("GET /api/clips/jobs", viewer, s.listClipJobs)
	h("POST /api/clips/jobs", editor, s.startClips)
	h("GET /api/clips/jobs/{id}", viewer, s.getClipJob)
	h("POST /api/clips/jobs/{id}/metadata", editor, s.rewriteClipMetadata)
	h("POST /api/clips/jobs/{id}/trailer", editor, s.makeTrailer)
	h("GET /api/clips/jobs/{id}/trailer.mp4", viewer, s.trailerFile)
	h("GET /api/clips/file/{clipId}", viewer, s.clipFile)
	h("GET /api/clips/thumb/{clipId}", viewer, s.clipThumb)
	h("GET /api/clips/rating/{clipId}", viewer, s.clipRating)
	h("POST /api/clips/review/{clipId}", editor, s.clipReview)
	h("GET /api/clips/jobs/{id}/delivery.zip", viewer, s.clipDelivery)
	h("GET /api/shorts/methodology", viewer, s.shortsMethodology)
	h("GET /api/clipengine", viewer, s.clipEngineStatus)
	h("POST /api/clipengine/install", admin, s.installClipEngine)
	h("POST /api/clipengine/start", admin, s.startClipEngine)
	h("POST /api/clipengine/stop", admin, s.stopClipEngine)
	h("POST /api/clipengine/remove", admin, s.removeClipEngine)
	h("GET /api/clipengine/log", admin, s.clipEngineLog)
	// Clip editor: pass-through to the built-in engine (clips/{id}/..., jobs/{id}).
	h("GET /api/clipengine/x/{path...}", viewer, s.clipEngineProxy)
	h("POST /api/clipengine/x/{path...}", editor, s.clipEngineProxy)
	// Called by the built-in clip engine only (token of its run, this machine).
	h("POST /api/internal/llm", public, s.internalLLM)

	// discovery & leads
	h("GET /api/discovery/niches", viewer, s.niches)
	h("POST /api/discovery/run", editor, s.runDiscovery)
	h("GET /api/discovery/runs", viewer, s.listRuns)
	h("GET /api/discovery/runs/{id}", viewer, s.getRun)
	h("GET /api/leads", viewer, s.leads)
	h("GET /api/export/creators.csv", viewer, s.exportCreators)

	// settings & system
	h("GET /api/settings", viewer, s.getSettings)
	h("PUT /api/settings", admin, s.putSettings)
	h("GET /api/system", viewer, s.system)
	h("GET /api/system/backup", admin, s.backup)
	h("GET /api/system/update", viewer, s.checkUpdate)
	h("POST /api/system/update", admin, s.installUpdate)
	h("GET /api/integrations", viewer, s.integrations)

	// YouTube publishing (OAuth)
	h("GET /api/youtube/accounts", viewer, s.ytAccounts)
	h("GET /api/performance/status", viewer, s.performanceStatus)
	h("POST /api/performance/sync", editor, s.performanceSync)
	h("GET /api/creators/{id}/performance", viewer, s.creatorPerformance)
	h("POST /api/creators/{id}/studio-stats", editor, s.studioStatsImport)
	h("GET /api/videos/{id}/performance", viewer, s.videoPerformance)
	h("GET /api/videos/{id}/retention", viewer, s.videoRetention)
	h("POST /api/videos/{id}/retention-review", editor, s.retentionReview)
	h("DELETE /api/youtube/accounts/{id}", admin, s.ytDisconnect)
	h("GET /api/youtube/oauth/start", editor, s.ytOAuthStart)
	h("GET /api/youtube/oauth/callback", public, s.ytOAuthCallback)
	h("GET /api/youtube/invites", viewer, s.ytInvites)
	h("POST /api/youtube/invites", editor, s.createInvite)
	h("POST /api/youtube/invites/complete", editor, s.completeInvite)
	h("DELETE /api/youtube/invites/{id}", editor, s.deleteInvite)

	// Instagram + TikTok: connect, look up, import, edit, score, rewrite (social.go)
	h("GET /api/social/status", viewer, s.socialStatus)
	h("GET /api/social/methodology", viewer, s.socialMethodology)
	h("GET /api/social/oauth/{platform}/start", editor, s.socialOAuthStart)
	h("GET /api/social/oauth/{platform}/callback", public, s.socialOAuthCallback)
	h("DELETE /api/social/discovery", admin, s.socialDiscoveryDisconnect)
	h("GET /api/creators/{id}/social", viewer, s.creatorSocial)
	h("POST /api/creators/{id}/social/discover", editor, s.socialDiscover)
	h("POST /api/creators/{id}/social/import", editor, s.socialImport)
	h("PATCH /api/creators/{id}/social/{platform}", editor, s.socialPatch)
	h("DELETE /api/creators/{id}/social/{platform}", editor, s.socialDisconnect)
	h("POST /api/creators/{id}/social/{platform}/refresh", editor, s.socialRefreshHandler)
	h("POST /api/creators/{id}/social/{platform}/rewrite", editor, s.socialRewrite)

	// static
	s.mux.HandleFunc("GET /media/", s.serveMedia)
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, http.StatusNotFound, "unknown endpoint %s %s", r.Method, r.URL.Path)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		s.serveWeb(w, r)
	})
}
