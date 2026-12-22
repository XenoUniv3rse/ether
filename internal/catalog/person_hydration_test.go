package catalog

import (
	"context"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/tmdb"
)

type personHydrationProbe struct {
	TMDB
	requests int
}

func (p *personHydrationProbe) PersonCombinedCredits(context.Context, int64) (*tmdb.PersonCombinedCredits, error) {
	p.requests++
	return nil, nil
}

func TestPersonHydrationUsesEightStoredTitles(t *testing.T) {
	ctx := context.Background()
	c := newChunkTestCatalog(t)
	const personID int64 = 777
	probe := &personHydrationProbe{}
	for i := int64(1); i <= 8; i++ {
		title := core.Title{
			Key: core.MovieKey(i), Type: core.TypeMovie, Title: "Film",
			Cast: []core.Person{{TMDB: personID, Name: "Person", Role: "Lead"}, {TMDB: personID, Name: "Person", Role: "Support"}},
		}
		title.IDs.TMDB = i
		if err := c.UpsertTitle(ctx, title, true); err != nil {
			t.Fatal(err)
		}
		if i == 7 {
			c.hydratePersonCredits(ctx, probe, probe, personID)
			if probe.requests != 1 {
				t.Fatalf("seven distinct credits: %d TMDB requests, want 1", probe.requests)
			}
		}
	}
	c.hydratePersonCredits(ctx, probe, probe, personID)
	if probe.requests != 1 {
		t.Fatalf("eight distinct credits: %d cumulative TMDB requests, want 1", probe.requests)
	}
}
