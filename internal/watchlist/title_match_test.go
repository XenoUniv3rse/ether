package watchlist

import (
	"context"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestRekeyAndRepairTitleSnapshots(t *testing.T) {
	s, _, _, _, src, _ := setup(t)
	ctx := context.Background()
	old := src.titles[0]
	next := old
	next.Key, next.Title = core.MovieKey(100), "Rematched"
	s.o.Catalog = fakeCatalog{titles: map[core.RatingKey]core.Title{next.Key: next}}
	u := &core.User{ID: 1}
	if _, err := s.db.Exec(`INSERT INTO watchlist_items(user_id,item_key,source,title,added,checked,available,notified,warmed)
		VALUES(1,?,'manual','old',11,12,13,14,15)`, old.Key); err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := RekeyTitle(ctx, tx, &old, &next, nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		items, err := s.Items(ctx, u)
		if err != nil || len(items) != 1 || items[0].Title.Key != next.Key || items[0].Title.Title != next.Title {
			t.Fatalf("items = %+v, %v", items, err)
		}
		var kept int
		err = s.db.QueryRow(`SELECT COUNT(*) FROM watchlist_items WHERE item_key=? AND
			added=11 AND checked=12 AND available=13 AND notified=14 AND warmed=15`, next.Key).Scan(&kept)
		if err != nil || kept != 1 {
			t.Fatalf("rows with preserved timestamps = %d, %v", kept, err)
		}
	}
	check()
	if _, err := s.db.Exec(`UPDATE watchlist_items SET title=? WHERE item_key=?`, next.Title, next.Key); err != nil {
		t.Fatal(err)
	}
	if repaired, err := s.RepairTitleSnapshots(ctx, s.o.Catalog.Get); err != nil || !repaired {
		t.Fatalf("repair = %v, %v", repaired, err)
	}
	check()
}
