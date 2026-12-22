package catalog

import (
	"context"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestPersonCreditTitlesSortsBatchedCredits(t *testing.T) {
	ctx := context.Background()
	c := newChunkTestCatalog(t)
	const firstPerson, secondPerson = 1640, 1641
	lessPopular, morePopular := core.MovieKey(101), core.MovieKey(102)
	for _, title := range []core.Title{
		{Key: lessPopular, Type: core.TypeMovie, Title: "First Film", Popularity: 10, Cast: []core.Person{{TMDB: firstPerson, Name: "First Person"}}},
		{Key: morePopular, Type: core.TypeMovie, Title: "Second Film", Popularity: 120, Cast: []core.Person{{TMDB: firstPerson, Name: "First Person"}, {TMDB: secondPerson, Name: "Second Person"}}},
	} {
		title.IDs.TMDB = title.Key.TMDB()
		title.Released = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
		if err := c.UpsertTitle(ctx, title, true); err != nil {
			t.Fatal(err)
		}
	}

	types := []core.MediaType{core.TypeMovie}
	for _, people := range [][]int64{{firstPerson}, {secondPerson, firstPerson}} {
		credits, titles, err := c.PersonCreditTitles(ctx, people, types, 10, 0)
		if err != nil {
			t.Fatalf("credits for %v: %v", people, err)
		}
		first := credits[firstPerson]
		if len(first) != 2 || first[0].Key != morePopular || first[1].Key != lessPopular {
			t.Fatalf("first person's credits for %v: %+v", people, first)
		}
		if len(people) == 2 {
			second := credits[secondPerson]
			if len(second) != 1 || second[0].Key != morePopular {
				t.Fatalf("second person's credits: %+v", second)
			}
		}
		if titles[lessPopular].Title != "First Film" || titles[morePopular].Title != "Second Film" {
			t.Fatalf("credited title rows: %+v", titles)
		}
	}
}
