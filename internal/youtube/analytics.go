package youtube

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"kleos/internal/model"
)

// Real performance data of a channel the owner connected (OAuth):
//
//   - YouTube Analytics API v2 (reports.query): views, engaged views, watch
//     time, average view duration / percentage, likes, comments, shares,
//     subscribers and audience retention, per video and day (48-72 h delay).
//   - YouTube Reporting API (bulk CSV reports): thumbnail impressions and
//     impressions click-through rate per video and day (report type
//     channel_reach_basic_a1, since January 2026). A new job creates the
//     reports of the 30 days before it; new reports appear about 48 h later.
//
// Both need the scopes yt-analytics.readonly and youtube.readonly.
const (
	ScopeAnalytics   = "https://www.googleapis.com/auth/yt-analytics.readonly"
	ScopeYouTubeRead = "https://www.googleapis.com/auth/youtube.readonly"

	ReachReportType = "channel_reach_basic_a1"
)

var (
	analyticsBase = "https://youtubeanalytics.googleapis.com/v2"
	reportingBase = "https://youtubereporting.googleapis.com/v1"
	analyticsHTTP = &http.Client{Timeout: 2 * time.Minute}
)

// HasAnalyticsScope reports whether a granted scope list includes analytics.
func HasAnalyticsScope(scopes string) bool {
	return strings.Contains(scopes, ScopeAnalytics)
}

// DailyMetrics is one video on one day (model.VideoDay).
type DailyMetrics = model.VideoDay

// analyticsTable is the reports.query answer.
type analyticsTable struct {
	ColumnHeaders []struct {
		Name string `json:"name"`
	} `json:"columnHeaders"`
	Rows [][]json.RawMessage `json:"rows"`
}

const dailyMetricList = "views,engagedViews,estimatedMinutesWatched,averageViewDuration,averageViewPercentage,likes,comments,shares,subscribersGained,subscribersLost"

// DailyVideoMetrics returns per-day metrics of videos (at most 200 ids per
// call; the caller splits longer lists) between start and end (inclusive).
func DailyVideoMetrics(ctx context.Context, t *Token, videoIDs []string, start, end time.Time) ([]DailyMetrics, error) {
	if len(videoIDs) == 0 {
		return nil, nil
	}
	if len(videoIDs) > 200 {
		return nil, fmt.Errorf("%w: at most 200 videos per call", ErrInvalidInput)
	}
	q := url.Values{
		"ids":        {"channel==MINE"},
		"startDate":  {start.Format("2006-01-02")},
		"endDate":    {end.Format("2006-01-02")},
		"dimensions": {"day,video"},
		"metrics":    {dailyMetricList},
		"filters":    {"video==" + strings.Join(videoIDs, ",")},
		"sort":       {"day"},
	}
	var tab analyticsTable
	if err := analyticsCall(ctx, t, analyticsBase+"/reports?"+q.Encode(), "reports.query", &tab); err != nil {
		return nil, err
	}
	return parseDailyTable(tab)
}

func parseDailyTable(tab analyticsTable) ([]DailyMetrics, error) {
	return parseDaily(tab, false)
}

func parseDaily(tab analyticsTable, allowNoVideo bool) ([]DailyMetrics, error) {
	idx := map[string]int{}
	for i, h := range tab.ColumnHeaders {
		idx[h.Name] = i
	}
	if _, ok := idx["day"]; !ok {
		return nil, errors.New("youtube analytics: answer has no day column")
	}
	if _, ok := idx["video"]; !ok && !allowNoVideo {
		return nil, errors.New("youtube analytics: answer has no video column")
	}
	out := make([]DailyMetrics, 0, len(tab.Rows))
	for _, row := range tab.Rows {
		str := func(name string) string {
			i, ok := idx[name]
			if !ok || i >= len(row) {
				return ""
			}
			var s string
			_ = json.Unmarshal(row[i], &s)
			return s
		}
		num := func(name string) *float64 {
			i, ok := idx[name]
			if !ok || i >= len(row) {
				return nil
			}
			var f float64
			if json.Unmarshal(row[i], &f) != nil {
				return nil
			}
			return &f
		}
		integer := func(name string) *int64 {
			if f := num(name); f != nil {
				v := int64(*f)
				return &v
			}
			return nil
		}
		out = append(out, DailyMetrics{
			VideoID: str("video"), Day: str("day"),
			Views: integer("views"), EngagedViews: integer("engagedViews"), MinutesWatched: num("estimatedMinutesWatched"),
			AvgViewDuration: num("averageViewDuration"), AvgViewPercentage: num("averageViewPercentage"),
			Likes: integer("likes"), Comments: integer("comments"), Shares: integer("shares"),
			SubscribersGained: integer("subscribersGained"), SubscribersLost: integer("subscribersLost"),
		})
	}
	return out, nil
}

// RetentionPoint is one point of the audience retention curve.
type RetentionPoint struct {
	At       float64 `json:"at"`       // share of the video length, 0.01-1
	Watching float64 `json:"watching"` // audienceWatchRatio (can be > 1 with rewatches)
	Relative float64 `json:"relative"` // relativeRetentionPerformance vs similar videos, 0-1
}

// Retention returns the retention curve of one video (organic audience).
func Retention(ctx context.Context, t *Token, videoID string, start, end time.Time) ([]RetentionPoint, error) {
	q := url.Values{
		"ids":        {"channel==MINE"},
		"startDate":  {start.Format("2006-01-02")},
		"endDate":    {end.Format("2006-01-02")},
		"dimensions": {"elapsedVideoTimeRatio"},
		"metrics":    {"audienceWatchRatio,relativeRetentionPerformance"},
		"filters":    {"video==" + videoID + ";audienceType==ORGANIC"},
	}
	var tab analyticsTable
	if err := analyticsCall(ctx, t, analyticsBase+"/reports?"+q.Encode(), "reports.query", &tab); err != nil {
		return nil, err
	}
	out := make([]RetentionPoint, 0, len(tab.Rows))
	for _, row := range tab.Rows {
		if len(row) < 3 {
			continue
		}
		var p RetentionPoint
		_ = json.Unmarshal(row[0], &p.At)
		_ = json.Unmarshal(row[1], &p.Watching)
		_ = json.Unmarshal(row[2], &p.Relative)
		out = append(out, p)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Reporting API (impressions + CTR)
// ---------------------------------------------------------------------------

// ReportJob is a Reporting API job.
type ReportJob struct {
	ID           string `json:"id"`
	ReportTypeID string `json:"reportTypeId"`
	Name         string `json:"name"`
	CreateTime   string `json:"createTime"`
}

// EnsureReachJob returns the id of the channel's reach job, creating it
// when it does not exist.
func EnsureReachJob(ctx context.Context, t *Token) (string, error) {
	var list struct {
		Jobs []ReportJob `json:"jobs"`
	}
	if err := analyticsCall(ctx, t, reportingBase+"/jobs", "jobs.list", &list); err != nil {
		return "", err
	}
	for _, j := range list.Jobs {
		if j.ReportTypeID == ReachReportType {
			return j.ID, nil
		}
	}
	body, _ := json.Marshal(map[string]string{"reportTypeId": ReachReportType, "name": "kleos-reach"})
	var created ReportJob
	if err := authedCallClient(ctx, analyticsHTTP, t, http.MethodPost, reportingBase+"/jobs", "application/json", body, "jobs.create", &created); err != nil {
		return "", err
	}
	if created.ID == "" {
		return "", errors.New("youtube reporting: jobs.create returned no id")
	}
	return created.ID, nil
}

// Report is one generated report file.
type Report struct {
	ID          string `json:"id"`
	StartTime   string `json:"startTime"`
	EndTime     string `json:"endTime"`
	CreateTime  string `json:"createTime"`
	DownloadURL string `json:"downloadUrl"`
}

// ListReports lists the reports of a job created after createdAfter (RFC 3339, may be "").
func ListReports(ctx context.Context, t *Token, jobID, createdAfter string) ([]Report, error) {
	var out []Report
	page := ""
	for i := 0; i < 50; i++ {
		q := url.Values{}
		if createdAfter != "" {
			q.Set("createdAfter", createdAfter)
		}
		if page != "" {
			q.Set("pageToken", page)
		}
		var res struct {
			Reports       []Report `json:"reports"`
			NextPageToken string   `json:"nextPageToken"`
		}
		u := reportingBase + "/jobs/" + url.PathEscape(jobID) + "/reports"
		if len(q) > 0 {
			u += "?" + q.Encode()
		}
		if err := analyticsCall(ctx, t, u, "jobs.reports.list", &res); err != nil {
			return nil, err
		}
		out = append(out, res.Reports...)
		if res.NextPageToken == "" {
			break
		}
		page = res.NextPageToken
	}
	return out, nil
}

// DownloadReachReport downloads one reach CSV and returns its rows.
func DownloadReachReport(ctx context.Context, t *Token, downloadURL string) ([]DailyMetrics, error) {
	if t == nil || t.AccessToken == "" {
		return nil, fmt.Errorf("%w: no access token", ErrUnauthorized)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+t.AccessToken)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := analyticsHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("youtube reporting download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return nil, parseAPIError("reports.download", resp.StatusCode, data)
	}
	var r io.Reader = resp.Body
	if strings.Contains(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		r = gz
	}
	return ParseReachCSV(io.LimitReader(r, 256<<20))
}

// ParseReachCSV reads a reach report: date, channel_id, video_id,
// video_thumbnail_impressions, video_thumbnail_impressions_ctr. The CTR is
// returned on a 0-1 scale (a file on a 0-100 scale is detected).
func ParseReachCSV(r io.Reader) ([]DailyMetrics, error) {
	cr := csv.NewReader(bufio.NewReader(r))
	cr.FieldsPerRecord = -1
	head, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("reach report: %w", err)
	}
	col := map[string]int{}
	for i, h := range head {
		col[strings.TrimSpace(strings.TrimPrefix(h, "\uFEFF"))] = i
	}
	for _, need := range []string{"date", "video_id", "video_thumbnail_impressions"} {
		if _, ok := col[need]; !ok {
			return nil, fmt.Errorf("reach report: column %s missing", need)
		}
	}
	ctrCol, hasCTR := col["video_thumbnail_impressions_ctr"]
	var out []DailyMetrics
	percent := false
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reach report: %w", err)
		}
		get := func(i int) string {
			if i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		day := get(col["date"])
		if len(day) == 8 { // 20261025
			day = day[:4] + "-" + day[4:6] + "-" + day[6:]
		}
		m := DailyMetrics{VideoID: get(col["video_id"]), Day: day}
		if m.VideoID == "" || len(m.Day) != 10 {
			continue
		}
		if v, err := strconv.ParseFloat(get(col["video_thumbnail_impressions"]), 64); err == nil {
			n := int64(v)
			m.Impressions = &n
		}
		if hasCTR {
			if v, err := strconv.ParseFloat(strings.TrimSuffix(get(ctrCol), "%"), 64); err == nil {
				if v > 1 {
					percent = true
				}
				m.CTR = &v
			}
		}
		out = append(out, m)
	}
	if percent {
		for i := range out {
			if out[i].CTR != nil {
				v := *out[i].CTR / 100
				out[i].CTR = &v
			}
		}
	}
	return out, nil
}

func analyticsCall(ctx context.Context, t *Token, rawURL, apiMethod string, out any) error {
	return authedCallClient(ctx, analyticsHTTP, t, http.MethodGet, rawURL, "", nil, apiMethod, out)
}

// TopVideos returns up to max (<= 200) video ids of the channel with the most
// views between start and end.
func TopVideos(ctx context.Context, t *Token, start, end time.Time, max int) ([]string, error) {
	if max <= 0 || max > 200 {
		max = 200
	}
	q := url.Values{
		"ids":        {"channel==MINE"},
		"startDate":  {start.Format("2006-01-02")},
		"endDate":    {end.Format("2006-01-02")},
		"dimensions": {"video"},
		"metrics":    {"views"},
		"sort":       {"-views"},
		"maxResults": {strconv.Itoa(max)},
	}
	var tab analyticsTable
	if err := analyticsCall(ctx, t, analyticsBase+"/reports?"+q.Encode(), "reports.query", &tab); err != nil {
		return nil, err
	}
	var out []string
	for _, row := range tab.Rows {
		if len(row) == 0 {
			continue
		}
		var id string
		if json.Unmarshal(row[0], &id) == nil && id != "" {
			out = append(out, id)
		}
	}
	return out, nil
}
