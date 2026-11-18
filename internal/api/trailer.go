package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"kleos/internal/clipengine"
	"kleos/internal/creative"
	"kleos/internal/jobs"
	"kleos/internal/model"
)

// The trailer of a clip job: one short video with the strongest opening of each Short.
// It works for clips of the built-in engine, which gives the words and the files.

const (
	trailerMaxClips = 12
	trailerMinClips = 3
)

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func (s *Server) trailerPath(jobID string) string {
	return filepath.Join(s.DataDir, "media", "trailers", jobID+".mp4")
}

// POST /api/clips/jobs/{id}/trailer
func (s *Server) makeTrailer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !idRe.MatchString(id) {
		writeErr(w, http.StatusBadRequest, "this clip job is not correct")
		return
	}
	cj, err := s.Store.GetClipJob(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	if cj.Engine != creative.EngineBuiltin || s.ClipEngine == nil {
		writeErr(w, http.StatusBadRequest, "a trailer needs the built-in clip engine: these clips come from another clip system")
		return
	}
	if len(cj.Clips) < trailerMinClips {
		writeErr(w, http.StatusBadRequest, "a trailer needs at least %d Shorts", trailerMinClips)
		return
	}
	user := userName(r)
	clips := append([]model.Clip(nil), cj.Clips...)
	job := s.Jobs.Start("clips", "Trailer of the Shorts", model.Job{CreatorID: cj.CreatorID, VideoID: cj.VideoID, CreatedBy: user},
		func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
			secs, n, err := s.buildTrailer(ctx, cj.ID, clips, ctl.Progress)
			if err != nil {
				return nil, err
			}
			fresh, err := s.Store.GetClipJob(ctx, cj.ID)
			if err != nil {
				return nil, err
			}
			fresh.Trailer = &model.ClipTrailer{Seconds: secs, Clips: n, CreatedAt: time.Now().UTC()}
			if err := s.Store.SaveClipJob(context.Background(), fresh); err != nil {
				return nil, err
			}
			s.Hub.Publish(jobs.Event{Type: "clips", Data: map[string]any{"id": cj.ID}})
			s.activityAs(user, "clips.trailer", fmt.Sprintf("Trailer of %d Shorts (%.0f seconds)", n, secs), cj.CreatorID, cj.VideoID)
			ctl.Progress(1, fmt.Sprintf("The trailer is ready: %.0f seconds from %d Shorts", secs, n))
			return map[string]any{"seconds": secs, "clips": n}, nil
		})
	ok(w, job)
}

// buildTrailer downloads the Shorts, chooses where to cut each one, and joins them.
func (s *Server) buildTrailer(ctx context.Context, jobID string, clips []model.Clip, progress func(float64, string)) (float64, int, error) {
	// The best chance first: it opens the trailer.
	score := func(c model.Clip) float64 {
		if c.Rating != nil {
			return c.Rating.Score*10 + c.Score/100
		}
		return c.Score / 10
	}
	sort.SliceStable(clips, func(i, j int) bool { return score(clips[i]) > score(clips[j]) })
	if len(clips) > trailerMaxClips {
		clips = clips[:trailerMaxClips]
	}
	dir, err := os.MkdirTemp("", "viewforge-trailer-*")
	if err != nil {
		return 0, 0, err
	}
	defer os.RemoveAll(dir)
	var pieces []clipengine.TrailerPiece
	for i, c := range clips {
		progress(0.05+0.7*float64(i)/float64(len(clips)), fmt.Sprintf("Reading the Short %d of %d", i+1, len(clips)))
		var det struct {
			Words []struct {
				Word  string  `json:"word"`
				Start float64 `json:"start"`
				End   float64 `json:"end"`
			} `json:"words"`
		}
		if err := s.Creative.EngineJSON(ctx, "/api/clips/"+c.ID, &det); err != nil {
			continue // a Short without words still gets a cut at the usual length
		}
		words := make([]clipengine.TrailerWord, 0, len(det.Words))
		for _, w := range det.Words {
			words = append(words, clipengine.TrailerWord{Word: w.Word, Start: w.Start, End: w.End})
		}
		file := filepath.Join(dir, fmt.Sprintf("clip%d.mp4", i))
		if err := s.downloadClip(ctx, c.ID, file); err != nil {
			continue
		}
		pieces = append(pieces, clipengine.TrailerPiece{File: file, Seconds: clipengine.TrailerCut(words, c.EndSec-c.StartSec)})
	}
	if len(pieces) < trailerMinClips {
		return 0, 0, errors.New("the engine gave fewer than 3 Shorts: try again in a minute")
	}
	progress(0.8, fmt.Sprintf("Joining %d pieces", len(pieces)))
	secs, err := s.ClipEngine.MakeTrailer(ctx, pieces, s.trailerPath(jobID))
	if err != nil {
		return 0, 0, err
	}
	return secs, len(pieces), nil
}

func (s *Server) downloadClip(ctx context.Context, clipID, to string) error {
	rc, _, err := s.Creative.ClipFileOn(ctx, creative.EngineBuiltin, clipID, false)
	if err != nil {
		return err
	}
	defer rc.Close()
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, rc)
	return err
}

// GET /api/clips/jobs/{id}/trailer.mp4 (download=1 saves it)
func (s *Server) trailerFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !idRe.MatchString(id) {
		writeErr(w, http.StatusBadRequest, "this clip job is not correct")
		return
	}
	f, err := os.Open(s.trailerPath(id))
	if err != nil {
		writeErr(w, http.StatusNotFound, "this job has no trailer yet")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="trailer.mp4"`)
	}
	http.ServeContent(w, r, "trailer.mp4", st.ModTime(), f)
}
