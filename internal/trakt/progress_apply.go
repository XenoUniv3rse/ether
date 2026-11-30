package trakt

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/state"
)

func (c *Client) resolveProgress(ctx context.Context, media string, item progressItem) (*core.Title, string, error) {
	ids, typ, label := item.Movie.IDs, core.TypeMovie, item.Movie.Title
	if media == "episodes" {
		ids, typ = item.Episode.IDs, core.TypeEpisode
		label = fmt.Sprintf("%s · S%02dE%02d", item.Show.Title, item.Episode.Season, item.Episode.Number)
	}
	if label == "" {
		label = fmt.Sprintf("#%d", ids.Trakt)
	}
	key, err := c.matchProgressIDs(ctx, ids, typ)
	if err != nil || key == 0 {
		return nil, label, err
	}
	t, err := c.progressCatalog.StoredTitle(ctx, key)
	if errors.Is(err, core.ErrNotFound) {
		return nil, label, nil
	}
	if err != nil || t == nil {
		return nil, label, err
	}
	if t.Type != typ || ids.TMDB > 0 && t.IDs.TMDB > 0 && ids.TMDB != t.IDs.TMDB ||
		ids.TVDB > 0 && t.IDs.TVDB > 0 && ids.TVDB != t.IDs.TVDB ||
		ids.IMDB != "" && t.IDs.IMDB != "" && ids.IMDB != t.IDs.IMDB {
		return nil, label, nil
	}
	return t, label, nil
}

// Use the intersection of available provider matches. Conflicting provider
// IDs, or multiple keys left after matching, are ambiguous.
func (c *Client) matchProgressIDs(ctx context.Context, ids traktIDs, typ core.MediaType) (core.RatingKey, error) {
	providers := []struct{ name, id string }{
		{"tmdb", strconv.FormatInt(ids.TMDB, 10)}, {"imdb", ids.IMDB}, {"tvdb", strconv.FormatInt(ids.TVDB, 10)},
	}
	var matches []core.RatingKey
	for _, provider := range providers {
		if provider.id == "" || provider.id == "0" {
			continue
		}
		keys, err := c.progressCatalog.KeysByProviderID(ctx, provider.name, provider.id, []core.MediaType{typ})
		if err != nil {
			return 0, err
		}
		if len(keys) == 0 {
			continue
		}
		if matches == nil {
			matches = keys
			continue
		}
		matches = slices.DeleteFunc(matches, func(key core.RatingKey) bool { return !slices.Contains(keys, key) })
		if len(matches) == 0 {
			return 0, nil
		}
	}
	if len(matches) != 1 {
		return 0, nil
	}
	return matches[0], nil
}

const progressEchoTime = 90 * time.Second
const progressEchoPercent = 1.0

func (c *Client) recordProgressEcho(ctx context.Context, userID int64, key core.RatingKey, link string, playback bool, progress float64) {
	if c.progressState == nil {
		return
	}
	// Record admission, including ambiguous transport failures. Trakt can
	// apply a scrobble before Ether receives the response.
	_, err := c.db.ExecContext(ctx, `INSERT INTO trakt_progress_echo(user_id,rating_key,playback,sent_at,progress)
		SELECT user_id,?,?,?,? FROM trakt_tokens WHERE user_id=? AND link_id=? AND direction='both'
		ON CONFLICT(user_id,rating_key,playback) DO UPDATE SET sent_at=excluded.sent_at,progress=excluded.progress
		WHERE excluded.sent_at>=trakt_progress_echo.sent_at`, key, boolInt(playback), c.now().UnixNano(), progress, userID, link)
	if err != nil && ctx.Err() == nil {
		c.log.Debug("trakt progress echo record failed", "user", userID, "err", err)
	}
}

func (imp *progressImport) isProgressEcho(ctx context.Context, key core.RatingKey, playback bool, at time.Time, progress float64) (bool, error) {
	var sentAt int64
	var sentProgress float64
	err := imp.client.db.QueryRowContext(ctx, `SELECT sent_at,progress FROM trakt_progress_echo
		WHERE user_id=? AND rating_key=? AND playback=?`, imp.userID, key, boolInt(playback)).Scan(&sentAt, &sentProgress)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && at.Sub(time.Unix(0, sentAt)).Abs() <= progressEchoTime &&
		(!playback || math.Abs(progress-sentProgress) <= progressEchoPercent), err
}

func (imp *progressImport) applyItem(ctx context.Context, section progressSection, item progressItem, title *core.Title) (int, error) {
	s := imp.client.progressState
	ws, err := s.Get(ctx, imp.userID, title.Key)
	if err != nil {
		return 0, err
	}
	if !section.playback {
		if ws.ViewCount > 0 && ws.ViewOffset == 0 && item.Watched.Sub(ws.LastViewedAt).Abs() <= progressEchoTime {
			return 0, nil
		}
		if echo, err := imp.isProgressEcho(ctx, title.Key, false, item.Watched, 0); err != nil || echo {
			return 0, err
		}
		watched := true
		return progressApplied(s.ApplyRemote(ctx, imp.userID, title.Key, &watched, item.Watched, nil, time.Time{}))
	}
	if !item.Paused.After(imp.liveClock(ctx, title.Key)) {
		return 0, nil
	}
	duration := title.Runtime
	if duration <= 0 {
		duration = ws.Duration
	}
	if duration <= 0 {
		return 0, nil
	}
	offset := time.Duration(float64(duration) * (item.Progress / 100))
	if ws.ViewOffset > 0 && item.Paused.Sub(ws.LastViewedAt).Abs() <= progressEchoTime &&
		math.Abs(float64(offset-ws.ViewOffset)/float64(duration)*100) <= progressEchoPercent {
		return 0, nil
	}
	if echo, err := imp.isProgressEcho(ctx, title.Key, true, item.Paused, item.Progress); err != nil || echo {
		return 0, err
	}
	return progressApplied(s.ApplyRemotePlayback(ctx, imp.userID, title.Key, offset, duration, item.Paused, time.Time{}))
}

func (imp *progressImport) removeItem(ctx context.Context, section progressSection, key core.RatingKey, removedAt, previous time.Time) (int, error) {
	s := imp.client.progressState
	if section.playback {
		if imp.liveClock(ctx, key).After(previous) {
			return 0, nil
		}
		return progressApplied(s.ApplyRemotePlayback(ctx, imp.userID, key, 0, 0, removedAt, previous))
	}
	return progressApplied(s.RemoveRemoteWatch(ctx, imp.userID, key, removedAt, previous))
}

func progressApplied(err error) (int, error) {
	if errors.Is(err, state.ErrLocalNewer) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return 1, nil
}
