package catalog

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func (c *Catalog) sourceScheduleRows(ctx context.Context, show core.RatingKey, order core.EpisodeOrder, tail string, args ...any) ([]DatedEpisode, error) {
	bind := append([]any{show, order.Source, order.Kind}, args...)
	// Preserve the provider date unless the owner locked the field. Sort and
	// filter on the same effective date we display in the console.
	dateSQL := "date(t.released_ts,'unixepoch')"
	if store.DialectOf(c.db) == store.Postgres {
		dateSQL = "to_char(to_timestamp(t.released_ts) AT TIME ZONE 'UTC','YYYY-MM-DD')"
	}
	tail = strings.ReplaceAll(tail, "e.air_date", "(CASE WHEN d.key IS NULL THEN e.air_date WHEN t.released_ts=0 OR t.released_ts=-62135596800 THEN '' ELSE "+dateSQL+" END)")
	rows, err := c.db.QueryContext(ctx, `SELECT e.episode_key,e.season,e.episode,
 CASE WHEN n.key IS NOT NULL THEN t.title ELSE e.title END,
 CASE WHEN s.key IS NOT NULL THEN t.summary ELSE e.summary END,
 e.air_date,CASE WHEN r.key IS NOT NULL THEN t.runtime_sec/60 ELSE e.runtime_min END,
 e.still,t.rating,t.manual_artwork,t.manual_type,
 CASE WHEN d.key IS NOT NULL THEN t.released_ts ELSE 0 END,COALESCE(d.key,0)
 FROM catalog_order_episodes e JOIN catalog_titles t ON t.key=e.episode_key
 LEFT JOIN catalog_title_overrides n ON n.key=t.key AND n.field='title'
 LEFT JOIN catalog_title_overrides s ON s.key=t.key AND s.field='summary'
 LEFT JOIN catalog_title_overrides r ON r.key=t.key AND r.field='runtimeMinutes'
 LEFT JOIN catalog_title_overrides d ON d.key=t.key AND d.field='releaseDate'
 WHERE e.show_key=? AND e.provider=? AND e.order_kind=? AND t.adult=0 `+tail, bind...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DatedEpisode
	for rows.Next() {
		var e DatedEpisode
		var date, manual string
		var dateOverride, dateLock int64
		var runtime int
		if err := rows.Scan(&e.Key, &e.Season, &e.Episode, &e.Title, &e.Summary, &date, &runtime, &e.Still, &e.Rating, &e.ManualArtwork, &manual, &dateOverride, &dateLock); err != nil {
			return nil, err
		}
		e.Released, e.Runtime = metadataDate(date), time.Duration(runtime)*time.Minute
		if dateLock != 0 {
			e.Released = time.Time{}
			if dateOverride != 0 {
				e.Released = time.Unix(dateOverride, 0).UTC()
			}
		}
		e.Manual = manual == "episode"
		out = append(out, e)
	}
	return out, rows.Err()
}

func (c *Catalog) providerTitleSchedule(ctx context.Context, show *core.Title, order core.EpisodeOrder, since time.Time, limit int) (*ShowSchedule, error) {
	if err := c.refreshProviderSchedule(ctx, show, order); err != nil {
		return nil, err
	}
	day := c.now().UTC().Format(time.DateOnly)
	out := &ShowSchedule{}
	seasons, _, err := c.orderManifest(ctx, show.Key, order)
	if err != nil {
		return nil, err
	}
	rows, err := c.db.QueryContext(ctx, `SELECT e.season,COUNT(*) FROM catalog_order_episodes e JOIN catalog_titles t ON t.key=e.episode_key
 LEFT JOIN catalog_title_overrides d ON d.key=t.key AND d.field='releaseDate'
 WHERE e.show_key=? AND e.provider=? AND e.order_kind=? AND t.adult=0
 AND ((e.provider<>'manual' AND d.key IS NULL AND e.air_date<>'' AND e.air_date<=?) OR ((e.provider='manual' OR d.key IS NOT NULL) AND t.released_ts<>0 AND t.released_ts<=?)) GROUP BY e.season`,
		show.Key, order.Source, order.Kind, day, c.now().Unix())
	if err != nil {
		return nil, err
	}
	aired := map[int]int{}
	for rows.Next() {
		var season, count int
		if err := rows.Scan(&season, &count); err != nil {
			rows.Close()
			return nil, err
		}
		aired[season] = count
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for _, season := range seasons {
		out.Seasons = append(out.Seasons, SeasonSummary{Key: season.key, ManualArtwork: season.artwork, Season: season.Season, Title: season.Title, Summary: season.Summary,
			Released: metadataDate(season.AirDate), Poster: season.PosterPath, Episodes: max(season.EpisodeCount, 0),
			Aired: aired[season.Season], Unmirrored: season.fetched == 0})
	}
	sort.SliceStable(out.Seasons, func(i, j int) bool {
		a, b := out.Seasons[i].Season, out.Seasons[j].Season
		return b == 0 || a != 0 && a < b
	})
	out.Window, err = c.sourceScheduleRows(ctx, show.Key, order, ` AND e.season>0 AND (e.air_date='' OR e.air_date>=?)
 ORDER BY CASE WHEN e.air_date='' THEN 1 ELSE 0 END,e.air_date,e.season,e.episode LIMIT ?`, orderDateBound(since), limit)
	if err != nil {
		return nil, err
	}
	last, err := c.sourceScheduleRows(ctx, show.Key, order, ` AND e.season>0 AND e.air_date<>'' AND e.air_date<=?
 ORDER BY e.air_date DESC,e.season DESC,e.episode DESC LIMIT 1`, day)
	if err != nil {
		return nil, err
	}
	if len(last) > 0 {
		out.Last = &last[0]
	}
	next, err := c.sourceScheduleRows(ctx, show.Key, order, ` AND e.season>0 AND e.air_date>?
 ORDER BY e.air_date,e.season,e.episode LIMIT 1`, day)
	if err != nil {
		return nil, err
	}
	if len(next) > 0 {
		out.Next = &next[0]
	} else {
		for i := range out.Window {
			e := &out.Window[i]
			if !e.Manual && e.Released.IsZero() && (out.Last == nil || e.Season > out.Last.Season || e.Season == out.Last.Season && e.Episode > out.Last.Episode) {
				out.Next = e
				break
			}
		}
	}
	return out, nil
}

func orderDateBound(t time.Time) string {
	t = t.UTC()
	if t != t.Truncate(24*time.Hour) {
		t = t.AddDate(0, 0, 1)
	}
	return t.Format(time.DateOnly)
}

func (c *Catalog) providerSeasonSchedule(ctx context.Context, show *core.Title, order core.EpisodeOrder, season int) ([]DatedEpisode, error) {
	seasons, err := c.ensureOrderManifest(ctx, show, order)
	if err != nil {
		return nil, err
	}
	if selected, ok := orderedSeason(seasons, season); ok {
		if err := c.ensureOrderSeason(ctx, show, order, selected); err != nil {
			return nil, err
		}
	}
	return c.sourceScheduleRows(ctx, show.Key, order, ` AND e.season=? ORDER BY e.episode LIMIT 1000`, season)
}
