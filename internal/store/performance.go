package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"kleos/internal/model"
)

// UpsertVideoDays stores daily performance rows. Fields that a row does not
// carry keep their stored value (analytics and reach data arrive apart).
func (s *Store) UpsertVideoDays(ctx context.Context, rows []model.VideoDay) error {
	if len(rows) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	get, err := tx.PrepareContext(ctx, "SELECT data FROM video_daily WHERE video_id = ? AND day = ?")
	if err != nil {
		return err
	}
	defer get.Close()
	put, err := tx.PrepareContext(ctx, `INSERT INTO video_daily(video_id, day, data) VALUES (?,?,?)
		ON CONFLICT(video_id, day) DO UPDATE SET data = excluded.data`)
	if err != nil {
		return err
	}
	defer put.Close()
	for _, r := range rows {
		if r.VideoID == "" || len(r.Day) != 10 {
			continue
		}
		var cur model.VideoDay
		var data string
		switch err := get.QueryRowContext(ctx, r.VideoID, r.Day).Scan(&data); {
		case err == nil:
			_ = json.Unmarshal([]byte(data), &cur)
		case errors.Is(err, sql.ErrNoRows):
		default:
			return err
		}
		mergeDay(&cur, r)
		if _, err := put.ExecContext(ctx, r.VideoID, r.Day, mustJSON(cur)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func mergeDay(dst *model.VideoDay, src model.VideoDay) {
	dst.VideoID, dst.Day = src.VideoID, src.Day
	setI := func(d **int64, v *int64) {
		if v != nil {
			*d = v
		}
	}
	setF := func(d **float64, v *float64) {
		if v != nil {
			*d = v
		}
	}
	setI(&dst.Views, src.Views)
	setI(&dst.EngagedViews, src.EngagedViews)
	setF(&dst.MinutesWatched, src.MinutesWatched)
	setF(&dst.AvgViewDuration, src.AvgViewDuration)
	setF(&dst.AvgViewPercentage, src.AvgViewPercentage)
	setI(&dst.Likes, src.Likes)
	setI(&dst.Comments, src.Comments)
	setI(&dst.Shares, src.Shares)
	setI(&dst.SubscribersGained, src.SubscribersGained)
	setI(&dst.SubscribersLost, src.SubscribersLost)
	setI(&dst.Impressions, src.Impressions)
	setF(&dst.CTR, src.CTR)
}

// VideoDays returns the daily rows of videos between from and to (YYYY-MM-DD,
// inclusive; "" = no limit), ordered by video and day.
func (s *Store) VideoDays(ctx context.Context, videoIDs []string, from, to string) ([]model.VideoDay, error) {
	out := []model.VideoDay{}
	for start := 0; start < len(videoIDs); start += 400 {
		end := min(start+400, len(videoIDs))
		chunk := videoIDs[start:end]
		q := "SELECT data FROM video_daily WHERE video_id IN (" + strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",") + ")"
		args := make([]any, 0, len(chunk)+2)
		for _, id := range chunk {
			args = append(args, id)
		}
		if from != "" {
			q += " AND day >= ?"
			args = append(args, from)
		}
		if to != "" {
			q += " AND day <= ?"
			args = append(args, to)
		}
		q += " ORDER BY video_id, day"
		rows, err := s.db.QueryContext(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var data string
			if err := rows.Scan(&data); err != nil {
				rows.Close()
				return nil, err
			}
			var d model.VideoDay
			if json.Unmarshal([]byte(data), &d) == nil {
				out = append(out, d)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// UpdateYouTubeAccount stores the account data (sync state) without the token.
func (s *Store) UpdateYouTubeAccount(ctx context.Context, a *model.YouTubeAccount) error {
	_, err := s.db.ExecContext(ctx, "UPDATE yt_accounts SET data = ? WHERE channel_id = ?", mustJSON(a), a.ChannelID)
	return err
}

// GetYouTubeAccount returns the account of a channel (without token).
func (s *Store) GetYouTubeAccount(ctx context.Context, channelID string) (*model.YouTubeAccount, error) {
	var id int64
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT id, data FROM yt_accounts WHERE channel_id = ?", channelID).Scan(&id, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var a model.YouTubeAccount
	if err := json.Unmarshal([]byte(data), &a); err != nil {
		return nil, err
	}
	a.ID = id
	return &a, nil
}
