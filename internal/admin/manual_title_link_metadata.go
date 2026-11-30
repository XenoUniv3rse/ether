package admin

import (
	"cmp"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"github.com/braedonsaunders/ether/internal/core"
	"golang.org/x/net/html"
)

type titleLinkFields struct {
	Title          string   `json:"title,omitempty"`
	OriginalTitle  string   `json:"originalTitle,omitempty"`
	Year           int      `json:"year,omitempty"`
	ReleaseDate    string   `json:"releaseDate,omitempty"`
	Summary        string   `json:"summary,omitempty"`
	Genres         []string `json:"genres,omitempty"`
	RuntimeMinutes int      `json:"runtimeMinutes,omitempty"`
	Language       string   `json:"language,omitempty"`
	ContentRating  string   `json:"contentRating,omitempty"`
	Cast           []string `json:"cast,omitempty"`
	IDs            core.IDs `json:"ids,omitzero"`
}

func (f titleLinkFields) withDefaults(other titleLinkFields) titleLinkFields {
	f.Title = cmp.Or(f.Title, other.Title)
	f.OriginalTitle = cmp.Or(f.OriginalTitle, other.OriginalTitle)
	f.Summary = cmp.Or(f.Summary, other.Summary)
	f.Language = cmp.Or(f.Language, other.Language)
	f.ContentRating = cmp.Or(f.ContentRating, other.ContentRating)
	f.RuntimeMinutes = cmp.Or(f.RuntimeMinutes, other.RuntimeMinutes)
	if f.ReleaseDate == "" && (f.Year == 0 || f.Year == other.Year) {
		f.ReleaseDate = other.ReleaseDate
	}
	f.Year = cmp.Or(f.Year, other.Year)
	if len(f.Genres) == 0 {
		f.Genres = other.Genres
	}
	if len(f.Cast) == 0 {
		f.Cast = other.Cast
	}
	f.IDs.IMDB = cmp.Or(other.IDs.IMDB, f.IDs.IMDB)
	f.IDs.TMDB = cmp.Or(other.IDs.TMDB, f.IDs.TMDB)
	f.IDs.TVDB = cmp.Or(other.IDs.TVDB, f.IDs.TVDB)
	return f
}

func limitTitleLinkText(value string, n int) string {
	value = strings.TrimSpace(value)
	if len(value) <= n {
		return value
	}
	for !utf8.RuneStart(value[n]) {
		n--
	}
	return strings.TrimSpace(value[:n])
}

func cleanTitleLinkList(values []string) []string {
	var result []string
	seen := make(map[string]bool)
	for _, value := range values {
		value = limitTitleLinkText(value, 128)
		key := strings.ToLower(value)
		if value != "" && !seen[key] {
			result = append(result, value)
			seen[key] = true
		}
		if len(result) == 64 {
			break
		}
	}
	return result
}

func (f *titleLinkFields) clean() {
	f.Title = limitTitleLinkText(f.Title, 300)
	f.OriginalTitle = limitTitleLinkText(f.OriginalTitle, 300)
	f.Summary = limitTitleLinkText(f.Summary, 16000)
	f.Language = limitTitleLinkText(f.Language, 35)
	f.ContentRating = limitTitleLinkText(f.ContentRating, 64)
	f.Cast = cleanTitleLinkList(f.Cast)
	f.Genres = cleanTitleLinkList(f.Genres)
	if f.Year < 1800 || f.Year > 2200 {
		f.Year = 0
	}
	f.ReleaseDate = strings.TrimSpace(f.ReleaseDate)
	// schema.org allows both Date and DateTime.
	if len(f.ReleaseDate) > len(time.DateOnly) {
		if _, err := time.Parse(time.RFC3339, f.ReleaseDate); err == nil {
			f.ReleaseDate = f.ReleaseDate[:len(time.DateOnly)]
		}
	}
	if date, err := time.Parse(time.DateOnly, f.ReleaseDate); err == nil && date.Year() >= 1800 && date.Year() <= 2200 {
		f.Year = date.Year()
	} else {
		if year, err := strconv.Atoi(f.ReleaseDate); err == nil && len(f.ReleaseDate) == 4 && year >= 1800 && year <= 2200 {
			f.Year = year
		}
		f.ReleaseDate = ""
	}
	if f.RuntimeMinutes < 0 || f.RuntimeMinutes > 14400 {
		f.RuntimeMinutes = 0
	}
	f.IDs.IMDB = strings.TrimSpace(f.IDs.IMDB)
	id, ok := strings.CutPrefix(f.IDs.IMDB, "tt")
	if !ok || len(f.IDs.IMDB) > 20 || titleLinkPositiveID(id) == 0 {
		f.IDs.IMDB = ""
	}
	// IDs must round-trip through the console's number inputs and JSON.
	if f.IDs.TMDB < 0 || f.IDs.TMDB >= 1<<53 {
		f.IDs.TMDB = 0
	}
	if f.IDs.TVDB < 0 || f.IDs.TVDB >= 1<<53 {
		f.IDs.TVDB = 0
	}
}

func titleLinkPositiveID(value string) int64 {
	n, err := strconv.ParseUint(value, 10, 53)
	if err != nil {
		return 0
	}
	return int64(n)
}

func titleLinkPageText(body *goquery.Selection) string {
	var text strings.Builder
	for _, root := range body.Nodes {
		for node := range root.Descendants() {
			if node.Type != html.TextNode {
				continue
			}
			value := limitTitleLinkText(node.Data, titleLinkMaxText-text.Len())
			if value != "" {
				text.WriteString(value)
				if text.Len() >= titleLinkMaxText {
					return text.String()
				}
				text.WriteByte('\n')
			}
		}
	}
	return text.String()
}

func readTitleLink(doc *goquery.Document, pageURL *url.URL) (titleLinkFields, string) {
	meta := map[string][]string{}
	doc.Find("meta[content]").Each(func(_ int, item *goquery.Selection) {
		key := strings.ToLower(cmp.Or(item.AttrOr("property", ""), item.AttrOr("name", "")))
		if value := strings.TrimSpace(item.AttrOr("content", "")); key != "" && value != "" {
			meta[key] = append(meta[key], value)
		}
	})
	first := func(key string) string {
		if values := meta[key]; len(values) != 0 {
			return values[0]
		}
		return ""
	}
	entry := titleLinkSchema(doc)
	fields := titleLinkFields{
		Title:         cmp.Or(schemaText(entry["name"]), first("og:title")),
		OriginalTitle: schemaText(entry["alternateName"]),
		Summary:       cmp.Or(schemaText(entry["description"]), first("og:description"), first("description")),
		ReleaseDate:   cmp.Or(schemaText(entry["datePublished"]), first("video:release_date")),
		Language:      schemaText(entry["inLanguage"]),
		Genres:        schemaStrings(entry["genre"]),
		ContentRating: cmp.Or(schemaText(entry["contentRating"]), first("video:content_rating")),
		Cast:          schemaNames(entry["actor"]),
	}
	fields.RuntimeMinutes = titleLinkRuntime(schemaText(entry["duration"]))
	if fields.RuntimeMinutes == 0 {
		if seconds, err := strconv.Atoi(first("video:duration")); err == nil && seconds > 0 && seconds <= 14400*60 {
			fields.RuntimeMinutes = (seconds + 30) / 60
		}
	}
	if len(fields.Cast) == 0 {
		fields.Cast = schemaNames(entry["actors"])
	}
	if len(fields.Genres) == 0 {
		fields.Genres = meta["video:tag"]
	}
	fields.addIDsFromURL(pageURL)
	for _, raw := range append(schemaStrings(entry["sameAs"]), schemaText(entry["url"]), first("og:url")) {
		fields.addIDsFromURL(parseTitleLinkURL(raw, pageURL))
	}
	for _, identifier := range schemaList(entry["identifier"]) {
		item, _ := identifier.(map[string]any)
		value := schemaText(item["value"])
		if number, ok := item["value"].(json.Number); ok {
			value = number.String()
		}
		switch strings.ToLower(schemaText(item["propertyID"])) {
		case "imdb":
			fields.IDs.IMDB = cmp.Or(fields.IDs.IMDB, value)
		case "tmdb":
			fields.IDs.TMDB = cmp.Or(fields.IDs.TMDB, titleLinkPositiveID(value))
		case "tvdb":
			fields.IDs.TVDB = cmp.Or(fields.IDs.TVDB, titleLinkPositiveID(value))
		}
	}
	fields.clean()

	for _, raw := range []string{
		schemaText(entry["image"]), schemaText(entry["thumbnailUrl"]),
		first("og:image:secure_url"), first("og:image"), first("og:image:url"), first("twitter:image"),
	} {
		if u := parseTitleLinkURL(raw, pageURL); u != nil {
			return fields, u.String()
		}
	}
	return fields, ""
}

func (f *titleLinkFields) addIDsFromURL(u *url.URL) {
	if u == nil {
		return
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		return
	}
	switch strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") {
	case "imdb.com", "m.imdb.com":
		if parts[0] == "title" && strings.HasPrefix(parts[1], "tt") && titleLinkPositiveID(parts[1][2:]) != 0 {
			f.IDs.IMDB = cmp.Or(f.IDs.IMDB, parts[1])
		}
	case "themoviedb.org":
		if parts[0] == "movie" || parts[0] == "tv" {
			id, _, _ := strings.Cut(parts[1], "-")
			f.IDs.TMDB = cmp.Or(f.IDs.TMDB, titleLinkPositiveID(id))
		}
	case "thetvdb.com":
		if parts[0] == "series" || parts[0] == "movies" {
			f.IDs.TVDB = cmp.Or(f.IDs.TVDB, titleLinkPositiveID(parts[1]))
		}
		if parts[0] == "dereferrer" && len(parts) >= 3 && (parts[1] == "series" || parts[1] == "movie") {
			f.IDs.TVDB = cmp.Or(f.IDs.TVDB, titleLinkPositiveID(parts[2]))
		}
	}
}

var titleLinkISODuration = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)(?:\.\d+)?S)?)?$`)

func titleLinkRuntime(raw string) int {
	parts := titleLinkISODuration.FindStringSubmatch(strings.ToUpper(raw))
	if parts == nil {
		return 0
	}
	factors := []int{86400, 3600, 60, 1}
	total := 0
	for i, part := range parts[1:] {
		if part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil || n > 14400*60/factors[i] {
			return 0
		}
		total += n * factors[i]
	}
	return (total + 30) / 60
}

func schemaList(value any) []any {
	if list, ok := value.([]any); ok {
		return list
	}
	if value == nil {
		return nil
	}
	return []any{value}
}

func schemaText(value any) string {
	for _, item := range schemaList(value) {
		switch v := item.(type) {
		case string:
			if value := strings.TrimSpace(v); value != "" {
				return value
			}
		case map[string]any:
			for _, key := range []string{"contentUrl", "url", "name", "@value", "@id"} {
				if value, ok := v[key].(string); ok && strings.TrimSpace(value) != "" {
					return strings.TrimSpace(value)
				}
			}
		}
	}
	return ""
}

func schemaStrings(value any) []string {
	var values []string
	for _, item := range schemaList(value) {
		if text := schemaText(item); text != "" {
			values = append(values, text)
		}
	}
	return values
}

func schemaNames(value any) []string {
	var names []string
	for _, item := range schemaList(value) {
		if person, ok := item.(map[string]any); ok {
			item = person["name"]
		}
		if name := schemaText(item); name != "" {
			names = append(names, name)
		}
	}
	return names
}

func titleLinkSchema(doc *goquery.Document) map[string]any {
	var result map[string]any
	doc.Find("script[type='application/ld+json']").EachWithBreak(func(_ int, script *goquery.Selection) bool {
		var data any
		dec := json.NewDecoder(strings.NewReader(script.Text()))
		dec.UseNumber()
		if dec.Decode(&data) == nil {
			result = titleLinkSchemaTitle(data, 0)
		}
		return result == nil
	})
	if result != nil {
		return result
	}
	// Some publisher pages use inline schema.org microdata instead of JSON-LD.
	scope := doc.Find("[itemscope][itemtype$='/Movie'], [itemscope][itemtype$='/TVSeries']").First()
	if scope.Length() == 0 {
		return nil
	}
	result = make(map[string]any)
	scope.Find("[itemprop]").Each(func(_ int, item *goquery.Selection) {
		// A nested Person's name belongs to the actor, not to the film.
		if parent := item.ParentsFiltered("[itemscope]").First(); !parent.IsSelection(scope) {
			return
		}
		value := cmp.Or(item.AttrOr("content", ""), item.AttrOr("datetime", ""), item.AttrOr("src", ""),
			item.AttrOr("href", ""), item.AttrOr("data", ""), strings.TrimSpace(item.Text()))
		if _, scoped := item.Attr("itemscope"); scoped {
			switch item.AttrOr("itemprop", "") {
			case "actor", "actors":
				name := item.Find("[itemprop=name]").First()
				value = cmp.Or(name.AttrOr("content", ""), strings.TrimSpace(name.Text()), value)
			case "image":
				image := item.Find("[itemprop=contentUrl], [itemprop=url]").First()
				value = cmp.Or(image.AttrOr("content", ""), image.AttrOr("src", ""), image.AttrOr("href", ""), value)
			}
		}
		for _, key := range strings.Fields(item.AttrOr("itemprop", "")) {
			if value != "" {
				result[key] = append(schemaList(result[key]), value)
			}
		}
	})
	return result
}

func titleLinkSchemaTitle(data any, depth int) map[string]any {
	if depth >= 8 {
		return nil
	}
	for _, value := range schemaList(data) {
		entry, ok := value.(map[string]any)
		if !ok {
			continue
		}
		for _, name := range schemaStrings(entry["@type"]) {
			if name == "Movie" || name == "TVSeries" || name == "https://schema.org/Movie" ||
				name == "https://schema.org/TVSeries" || name == "http://schema.org/Movie" || name == "http://schema.org/TVSeries" {
				return entry
			}
		}
		for _, key := range []string{"mainEntity", "@graph"} {
			if title := titleLinkSchemaTitle(entry[key], depth+1); title != nil {
				return title
			}
		}
	}
	return nil
}
