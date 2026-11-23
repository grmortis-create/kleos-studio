package youtube

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"kleos/internal/model"
)

// Videos of the signed-in channel owner, including unlisted, private and
// scheduled ones (the public API and the keyless reader see only public
// uploads), and their visibility.

// Visibility values of videos.status.privacyStatus.
const (
	VisibilityPublic   = "public"
	VisibilityUnlisted = "unlisted"
	VisibilityPrivate  = "private"
)

// OwnerVideos lists the newest uploads (at most max, <= 200) of the
// authorized channel with their visibility.
func OwnerVideos(ctx context.Context, t *Token, max int) ([]model.Video, error) {
	if max <= 0 || max > 200 {
		max = 50
	}
	var ch struct {
		Items []struct {
			ContentDetails struct {
				RelatedPlaylists struct {
					Uploads string `json:"uploads"`
				} `json:"relatedPlaylists"`
			} `json:"contentDetails"`
		} `json:"items"`
	}
	u := apiBase + "/channels?" + url.Values{"part": {"contentDetails"}, "mine": {"true"}}.Encode()
	if err := authedCall(ctx, t, http.MethodGet, u, "", nil, "channels.list", &ch); err != nil {
		return nil, err
	}
	if len(ch.Items) == 0 || ch.Items[0].ContentDetails.RelatedPlaylists.Uploads == "" {
		return nil, fmt.Errorf("%w: the Google account has no YouTube channel", ErrNotFound)
	}
	uploads := ch.Items[0].ContentDetails.RelatedPlaylists.Uploads
	var ids []string
	page := ""
	for len(ids) < max {
		q := url.Values{"part": {"contentDetails"}, "playlistId": {uploads}, "maxResults": {"50"}}
		if page != "" {
			q.Set("pageToken", page)
		}
		var pl struct {
			Items []struct {
				ContentDetails struct {
					VideoID string `json:"videoId"`
				} `json:"contentDetails"`
			} `json:"items"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := authedCall(ctx, t, http.MethodGet, apiBase+"/playlistItems?"+q.Encode(), "", nil, "playlistItems.list", &pl); err != nil {
			return nil, err
		}
		for _, it := range pl.Items {
			if id := it.ContentDetails.VideoID; IsVideoID(id) {
				ids = append(ids, id)
			}
		}
		if pl.NextPageToken == "" {
			break
		}
		page = pl.NextPageToken
	}
	// YouTube can add a new upload to the uploads playlist hours later: its own
	// search of the channel's newest videos (unlisted and private ones too)
	// often has it earlier. A failed search keeps the playlist list.
	if recent, err := ownerRecentIDs(ctx, t, 25); err == nil {
		seen := make(map[string]bool, len(ids))
		for _, id := range ids {
			seen[id] = true
		}
		var extra []string
		for _, id := range recent {
			if !seen[id] {
				extra = append(extra, id)
				seen[id] = true
			}
		}
		ids = append(extra, ids...)
	}
	if len(ids) > max {
		ids = ids[:max]
	}
	vs, err := ownerVideosByID(ctx, t, ids)
	if err != nil {
		return nil, err
	}
	// the newest first (the uploads playlist and the search can differ in order)
	sort.SliceStable(vs, func(i, j int) bool { return vs[i].PublishedAt.After(vs[j].PublishedAt) })
	return vs, nil
}

// ownerRecentIDs: the ids of the newest videos of the authorized channel from
// YouTube's search (search.list forMine, unlisted and private ones included).
func ownerRecentIDs(ctx context.Context, t *Token, n int) ([]string, error) {
	q := url.Values{"part": {"id"}, "forMine": {"true"}, "type": {"video"}, "order": {"date"}, "maxResults": {fmt.Sprint(n)}}
	var res struct {
		Items []struct {
			ID struct {
				VideoID string `json:"videoId"`
			} `json:"id"`
		} `json:"items"`
	}
	if err := authedCall(ctx, t, http.MethodGet, apiBase+"/search?"+q.Encode(), "", nil, "search.list", &res); err != nil {
		return nil, err
	}
	var ids []string
	for _, it := range res.Items {
		if IsVideoID(it.ID.VideoID) {
			ids = append(ids, it.ID.VideoID)
		}
	}
	return ids, nil
}

// OwnerVideo reads one video with the owner's token (private ones too).
func OwnerVideo(ctx context.Context, t *Token, id string) (*model.Video, error) {
	if !IsVideoID(id) {
		return nil, fmt.Errorf("%w: bad video id %q", ErrInvalidInput, id)
	}
	vs, err := ownerVideosByID(ctx, t, []string{id})
	if err != nil {
		return nil, err
	}
	if len(vs) == 0 {
		return nil, fmt.Errorf("%w: video %s (or not owned by this account)", ErrNotFound, id)
	}
	return &vs[0], nil
}

func ownerVideosByID(ctx context.Context, t *Token, ids []string) ([]model.Video, error) {
	var out []model.Video
	for i := 0; i < len(ids); i += 50 {
		part := ids[i:min(i+50, len(ids))]
		q := url.Values{"part": {"snippet,contentDetails,statistics,status"}, "id": {strings.Join(part, ",")}, "maxResults": {"50"}}
		var res struct {
			Items []apiVideo `json:"items"`
		}
		if err := authedCall(ctx, t, http.MethodGet, apiBase+"/videos?"+q.Encode(), "", nil, "videos.list", &res); err != nil {
			return nil, err
		}
		for _, av := range res.Items {
			out = append(out, videoFromAPI(av)) // IsShort: the caller checks it with Client.IsShort
		}
	}
	return out, nil
}

// SetVisibility changes a video's visibility. With publishAt (future) the
// video stays private and YouTube makes it public at that time. Every other
// status setting is kept (videos.update resets omitted status fields).
func SetVisibility(ctx context.Context, t *Token, id, privacy string, publishAt *time.Time) error {
	if !IsVideoID(id) {
		return fmt.Errorf("%w: bad video id %q", ErrInvalidInput, id)
	}
	switch privacy {
	case VisibilityPublic, VisibilityUnlisted, VisibilityPrivate:
	default:
		return fmt.Errorf("%w: visibility must be public, unlisted or private", ErrInvalidInput)
	}
	if publishAt != nil {
		if time.Until(*publishAt) < 2*time.Minute {
			return fmt.Errorf("%w: the publish time must be in the future", ErrInvalidInput)
		}
		privacy = VisibilityPrivate // YouTube requires private for a scheduled video
	}
	var cur struct {
		Items []struct {
			Status map[string]any `json:"status"`
		} `json:"items"`
	}
	getURL := apiBase + "/videos?" + url.Values{"part": {"status"}, "id": {id}}.Encode()
	if err := authedCall(ctx, t, http.MethodGet, getURL, "", nil, "videos.list", &cur); err != nil {
		return err
	}
	if len(cur.Items) == 0 || cur.Items[0].Status == nil {
		return fmt.Errorf("%w: video %s (or not owned by this account)", ErrNotFound, id)
	}
	status := map[string]any{}
	for _, k := range []string{"embeddable", "license", "publicStatsViewable", "selfDeclaredMadeForKids", "containsSyntheticMedia"} {
		if v, ok := cur.Items[0].Status[k]; ok && v != nil {
			status[k] = v
		}
	}
	status["privacyStatus"] = privacy
	if publishAt != nil {
		status["publishAt"] = publishAt.UTC().Format(time.RFC3339)
	}
	body, err := json.Marshal(map[string]any{"id": id, "status": status})
	if err != nil {
		return err
	}
	putURL := apiBase + "/videos?" + url.Values{"part": {"status"}}.Encode()
	return authedCall(ctx, t, http.MethodPut, putURL, "application/json", body, "videos.update", nil)
}
