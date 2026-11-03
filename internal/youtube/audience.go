package youtube

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"time"
)

// Who watches a channel (YouTube Analytics, signed-in viewers). YouTube
// returns no rows when a channel has too few viewers in the period.

// AgeGenderRow is the share of viewers of one age group and gender.
type AgeGenderRow struct {
	Age     string  `json:"age"`     // age13-17 ... age65-
	Gender  string  `json:"gender"`  // female | male | user_specified
	Percent float64 `json:"percent"` // 0-100
}

// CountryRow is the views from one country.
type CountryRow struct {
	Country string `json:"country"` // ISO 3166-1 alpha-2
	Views   int64  `json:"views"`
}

// AudienceAgeGender returns the age and gender of the viewers of the channel.
func AudienceAgeGender(ctx context.Context, t *Token, start, end time.Time) ([]AgeGenderRow, error) {
	q := url.Values{
		"ids":        {"channel==MINE"},
		"startDate":  {start.Format("2006-01-02")},
		"endDate":    {end.Format("2006-01-02")},
		"dimensions": {"ageGroup,gender"},
		"metrics":    {"viewerPercentage"},
		"sort":       {"gender,ageGroup"},
	}
	var tab analyticsTable
	if err := analyticsCall(ctx, t, analyticsBase+"/reports?"+q.Encode(), "reports.query", &tab); err != nil {
		return nil, err
	}
	out := make([]AgeGenderRow, 0, len(tab.Rows))
	for _, row := range tab.Rows {
		if len(row) < 3 {
			continue
		}
		var r AgeGenderRow
		_ = json.Unmarshal(row[0], &r.Age)
		_ = json.Unmarshal(row[1], &r.Gender)
		_ = json.Unmarshal(row[2], &r.Percent)
		out = append(out, r)
	}
	return out, nil
}

// AudienceCountries returns the views per country, most views first. max
// (<= 250) limits the rows; 250 covers every country.
func AudienceCountries(ctx context.Context, t *Token, start, end time.Time, max int) ([]CountryRow, error) {
	if max <= 0 || max > 250 {
		max = 250
	}
	q := url.Values{
		"ids":        {"channel==MINE"},
		"startDate":  {start.Format("2006-01-02")},
		"endDate":    {end.Format("2006-01-02")},
		"dimensions": {"country"},
		"metrics":    {"views"},
		"sort":       {"-views"},
		"maxResults": {strconv.Itoa(max)},
	}
	var tab analyticsTable
	if err := analyticsCall(ctx, t, analyticsBase+"/reports?"+q.Encode(), "reports.query", &tab); err != nil {
		return nil, err
	}
	out := make([]CountryRow, 0, len(tab.Rows))
	for _, row := range tab.Rows {
		if len(row) < 2 {
			continue
		}
		var r CountryRow
		_ = json.Unmarshal(row[0], &r.Country)
		var v float64
		_ = json.Unmarshal(row[1], &v)
		r.Views = int64(v)
		out = append(out, r)
	}
	return out, nil
}

// NamedViews is the views of one traffic source, device or kind of content.
type NamedViews struct {
	Name  string `json:"name"`
	Views int64  `json:"views"`
}

// ViewsBy returns the views of the channel per value of one dimension:
// insightTrafficSourceType, deviceType, subscribedStatus or creatorContentType.
func ViewsBy(ctx context.Context, t *Token, dimension string, start, end time.Time) ([]NamedViews, error) {
	q := url.Values{
		"ids":        {"channel==MINE"},
		"startDate":  {start.Format("2006-01-02")},
		"endDate":    {end.Format("2006-01-02")},
		"dimensions": {dimension},
		"metrics":    {"views"},
	}
	var tab analyticsTable
	if err := analyticsCall(ctx, t, analyticsBase+"/reports?"+q.Encode(), "reports.query", &tab); err != nil {
		return nil, err
	}
	out := make([]NamedViews, 0, len(tab.Rows))
	for _, row := range tab.Rows {
		if len(row) < 2 {
			continue
		}
		var r NamedViews
		_ = json.Unmarshal(row[0], &r.Name)
		var v float64
		_ = json.Unmarshal(row[1], &v)
		r.Views = int64(v)
		out = append(out, r)
	}
	return out, nil
}

// ChannelDaily returns the metrics of the whole channel per day. Unlike the
// sum over known videos, this includes live streams and every other upload.
func ChannelDaily(ctx context.Context, t *Token, start, end time.Time) ([]DailyMetrics, error) {
	q := url.Values{
		"ids":        {"channel==MINE"},
		"startDate":  {start.Format("2006-01-02")},
		"endDate":    {end.Format("2006-01-02")},
		"dimensions": {"day"},
		"metrics":    {dailyMetricList},
		"sort":       {"day"},
	}
	var tab analyticsTable
	if err := analyticsCall(ctx, t, analyticsBase+"/reports?"+q.Encode(), "reports.query", &tab); err != nil {
		return nil, err
	}
	return parseDaily(tab, true)
}

// OverrideEndpoints points every YouTube call at one server and returns a
// function that restores them. Other packages use it in their tests.
func OverrideEndpoints(base string) (restore func()) {
	a, b, c, d := analyticsBase, reportingBase, apiBase, wwwBase
	analyticsBase, reportingBase, apiBase, wwwBase = base, base, base, base
	return func() { analyticsBase, reportingBase, apiBase, wwwBase = a, b, c, d }
}
