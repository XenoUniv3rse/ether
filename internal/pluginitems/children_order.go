package pluginitems

import (
	"context"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pluginitems", 30, `
CREATE INDEX IF NOT EXISTS plugin_items_parent_order ON plugin_items(library_id, parent_ref, idx, item_ref)
	WHERE parent_ref <> '';`)
}

// StoredChildrenAfter pages one parent's raw children in index order without a
// total, art hydration, or visibility predicates that could scan past the page.
func (s *Service) StoredChildrenAfter(ctx context.Context, lib core.LibraryID, parent core.ItemRef, after core.KindItem, limit int) ([]core.KindItem, bool, error) {
	from := "plugin_items"
	if store.DialectOf(s.db) == store.SQLite {
		from += " INDEXED BY plugin_items_parent_order"
	}
	query := `SELECT ` + itemCols + ` FROM ` + from + ` WHERE library_id = ? AND parent_ref = ? AND parent_ref <> ''`
	args := []any{int64(lib), string(parent)}
	if after.Ref != "" {
		query += ` AND (idx, item_ref) > (?, ?)`
		args = append(args, after.Index, string(after.Ref))
	}
	query += ` ORDER BY idx, item_ref LIMIT ?`
	items, err := s.queryItems(ctx, query, append(args, limit+1), false)
	if len(items) > limit {
		return items[:limit], true, err
	}
	return items, false, err
}
