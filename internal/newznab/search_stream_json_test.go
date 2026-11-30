package newznab

import (
	"reflect"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestJSONStreamArrivesOnlyForFeedItems(t *testing.T) {
	const item = `{"title":"Release","guid":"id","link":"https://example.invalid/download/id","attr":[{"title":"Nested metadata"}]}`
	for _, tc := range []struct {
		name string
		feed string
	}{
		{"RSS array", `{"rss":{"channel":{"title":"Index","link":"https://example.invalid","image":{"title":"Logo","link":"https://example.invalid/logo"},"item":[` + item + `]}}}`},
		{"RSS singleton", `{"rss":{"channel":{"title":"Index","item":` + item + `}}}`},
		{"root array", `[` + item + `]`},
		{"wrapped array", `{"releases":[` + item + `]}`},
		{"array wrapper", `[{"channel":{"item":[` + item + `]}}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var arrived []core.Release
			final, err := parseJSONStream(strings.NewReader(tc.feed), "test", func(rs []core.Release) {
				arrived = append(arrived, rs...)
			})
			if err != nil || len(final) != 1 || !reflect.DeepEqual(arrived, final) {
				t.Fatalf("arrivals=%+v final=%+v err=%v", arrived, final, err)
			}
		})
	}
}
