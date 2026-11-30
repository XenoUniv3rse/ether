package screens

import (
	"context"
	"database/sql"
	"encoding/json"
	"sync"
	"time"

	"github.com/braedonsaunders/ether/internal/store"
)

// The owner's per-app switches for document screens and surfaces ("Show in
// apps"). A switch the owner has never touched follows the manifest's
// default; once set it is sticky across plugin updates and restarts.

func init() {
	store.Register("plugin_screen_publish", 1, `
CREATE TABLE plugin_screen_publish (
	plugin_id TEXT NOT NULL,
	kind TEXT NOT NULL,
	item_id TEXT NOT NULL,
	frontend TEXT NOT NULL,
	enabled INTEGER NOT NULL,
	updated_at BIGINT NOT NULL,
	PRIMARY KEY(plugin_id, kind, item_id, frontend)
);
`)
}

// PublishStore holds the switches in memory, backed by the database.
type PublishStore struct {
	db *sql.DB

	mu     sync.Mutex
	loaded bool
	values map[publishKey]bool

	orderMu     sync.Mutex
	orderLoaded bool
	order       map[string][]string
}

type publishKey struct {
	plugin, kind, id, frontend string
}

// NewPublishStore returns a store over db (nil keeps it in memory).
func NewPublishStore(db *sql.DB) *PublishStore {
	return &PublishStore{db: db, values: map[publishKey]bool{}}
}

// load runs with mu held. Keep locally persisted writes available if a read fails.
func (p *PublishStore) load(ctx context.Context) {
	if p.loaded || p.db == nil {
		return
	}
	rows, err := p.db.QueryContext(ctx, `SELECT plugin_id, kind, item_id, frontend, enabled FROM plugin_screen_publish`)
	if err != nil {
		return
	}
	defer rows.Close()
	values := make(map[publishKey]bool)
	for rows.Next() {
		var k publishKey
		var on int
		if err := rows.Scan(&k.plugin, &k.kind, &k.id, &k.frontend, &on); err != nil {
			return
		}
		values[k] = on == 1
	}
	if rows.Err() == nil {
		p.values = values
		p.loaded = true
	}
}

// Published reports the switch, or def when the owner never set it.
func (p *PublishStore) Published(ctx context.Context, pluginID, kind, id, frontendID string, def bool) bool {
	if p == nil {
		return def
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.load(ctx)
	v, ok := p.values[publishKey{pluginID, kind, id, frontendID}]
	if !ok {
		return def
	}
	return v
}

// Set records the owner's switch.
func (p *PublishStore) Set(ctx context.Context, pluginID, kind, id, frontendID string, enabled bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.db != nil {
		on := 0
		if enabled {
			on = 1
		}
		if _, err := p.db.ExecContext(ctx, `INSERT INTO plugin_screen_publish(plugin_id,kind,item_id,frontend,enabled,updated_at) VALUES(?,?,?,?,?,?)
			ON CONFLICT(plugin_id,kind,item_id,frontend) DO UPDATE SET enabled=excluded.enabled, updated_at=excluded.updated_at`,
			pluginID, kind, id, frontendID, on, time.Now().UnixMilli()); err != nil {
			return err
		}
	}
	p.values[publishKey{pluginID, kind, id, frontendID}] = enabled
	return nil
}

func init() {
	store.Register("plugin_screen_overlay_order", 1, `
CREATE TABLE plugin_screen_overlay_order (
	frontend TEXT PRIMARY KEY,
	ids TEXT NOT NULL,
	updated_at BIGINT NOT NULL
);
`)
}

// OverlayOrder is the owner's order of player overlays per app, by surface
// wire id: when more than two overlays share an anchor, the first two in this
// order show. Unlisted overlays follow in install order.
func (p *PublishStore) OverlayOrder(ctx context.Context, frontendID string) []string {
	if p == nil || p.db == nil {
		return nil
	}
	p.orderMu.Lock()
	defer p.orderMu.Unlock()
	p.loadOrder(ctx)
	return append([]string(nil), p.order[frontendID]...)
}

func (p *PublishStore) loadOrder(ctx context.Context) {
	if p.orderLoaded {
		return
	}
	rows, err := p.db.QueryContext(ctx, `SELECT frontend, ids FROM plugin_screen_overlay_order`)
	if err != nil {
		return
	}
	defer rows.Close()
	order := make(map[string][]string)
	for rows.Next() {
		var fe, raw string
		if err := rows.Scan(&fe, &raw); err != nil {
			return
		}
		var ids []string
		if json.Unmarshal([]byte(raw), &ids) == nil {
			order[fe] = ids
		}
	}
	if rows.Err() == nil {
		p.order = order
		p.orderLoaded = true
	}
}

// SetOverlayOrder records the owner's order (at most 64 ids).
func (p *PublishStore) SetOverlayOrder(ctx context.Context, frontendID string, ids []string) error {
	if len(ids) > 64 {
		ids = ids[:64]
	}
	p.orderMu.Lock()
	defer p.orderMu.Unlock()
	raw, _ := json.Marshal(ids)
	if p.db != nil {
		if _, err := p.db.ExecContext(ctx, `INSERT INTO plugin_screen_overlay_order(frontend, ids, updated_at) VALUES(?,?,?)
			ON CONFLICT(frontend) DO UPDATE SET ids=excluded.ids, updated_at=excluded.updated_at`, frontendID, string(raw), time.Now().UnixMilli()); err != nil {
			return err
		}
	}
	if p.order == nil {
		p.order = map[string][]string{}
	}
	p.order[frontendID] = append([]string(nil), ids...)
	return nil
}
