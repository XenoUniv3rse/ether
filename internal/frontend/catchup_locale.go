package frontend

import (
	"strings"

	"golang.org/x/text/language"
)

// CatchUpPresentation carries the client language's labels and short date/time
// format. Guide-supplied titles are displayed verbatim.
type CatchUpPresentation struct {
	Library, DateAired, Title              string
	RecentlyAired, Shows, ContinueWatching string
	airingLayout                           string
	Language                               string
}

var catchUpPresentations = []CatchUpPresentation{
	{Library: "Catch-up", DateAired: "Date Aired", Title: "Title", RecentlyAired: "Recently aired", Shows: "Shows", ContinueWatching: "Continue Watching", airingLayout: "1/2/2006, 3:04 PM", Language: "en-US"},
	{Library: "Archiv pořadů", DateAired: "Datum vysílání", Title: "Název", RecentlyAired: "Nedávno vysílané", Shows: "Pořady", ContinueWatching: "Pokračovat ve sledování", airingLayout: "2. 1. 2006 15:04", Language: "cs"},
	{Library: "Programarkiv", DateAired: "Sendedato", Title: "Titel", RecentlyAired: "Sendt for nylig", Shows: "Programmer", ContinueWatching: "Fortsæt med at se", airingLayout: "02.01.2006 15.04", Language: "da"},
	{Library: "Mediathek", DateAired: "Sendedatum", Title: "Titel", RecentlyAired: "Kürzlich ausgestrahlt", Shows: "Sendungen", ContinueWatching: "Weiterschauen", airingLayout: "02.01.2006, 15:04", Language: "de"},
	{Library: "Programas anteriores", DateAired: "Fecha de emisión", Title: "Título", RecentlyAired: "Emitidos recientemente", Shows: "Programas", ContinueWatching: "Seguir viendo", airingLayout: "2/1/2006, 15:04", Language: "es"},
	{Library: "Ohjelma-arkisto", DateAired: "Lähetyspäivä", Title: "Nimi", RecentlyAired: "Äskettäin esitetyt", Shows: "Ohjelmat", ContinueWatching: "Jatka katselua", airingLayout: "2.1.2006 klo 15.04", Language: "fi"},
	{Library: "Télévision de rattrapage", DateAired: "Date de diffusion", Title: "Titre", RecentlyAired: "Diffusés récemment", Shows: "Émissions", ContinueWatching: "Reprendre la lecture", airingLayout: "02/01/2006 15:04", Language: "fr"},
	{Library: "Programmi in replay", DateAired: "Data di trasmissione", Title: "Titolo", RecentlyAired: "Trasmessi di recente", Shows: "Programmi", ContinueWatching: "Continua a guardare", airingLayout: "02/01/2006, 15:04", Language: "it"},
	{Library: "見逃し配信", DateAired: "放送日", Title: "タイトル", RecentlyAired: "最近放送された番組", Shows: "番組", ContinueWatching: "視聴を続ける", airingLayout: "2006/01/02 15:04", Language: "ja"},
	{Library: "다시 보기", DateAired: "방송일", Title: "제목", RecentlyAired: "최근 방송", Shows: "프로그램", ContinueWatching: "이어서 보기", airingLayout: "2006. 1. 2. 15:04", Language: "ko"},
	{Library: "Programarkiv", DateAired: "Sendedato", Title: "Tittel", RecentlyAired: "Nylig sendt", Shows: "Programmer", ContinueWatching: "Fortsett å se", airingLayout: "02.01.2006, 15:04", Language: "nb"},
	{Library: "Uitzending gemist", DateAired: "Uitzenddatum", Title: "Titel", RecentlyAired: "Recent uitgezonden", Shows: "Programma’s", ContinueWatching: "Verder kijken", airingLayout: "02-01-2006 15:04", Language: "nl"},
	{Library: "Archiwum programów", DateAired: "Data emisji", Title: "Tytuł", RecentlyAired: "Ostatnio emitowane", Shows: "Programy", ContinueWatching: "Kontynuuj oglądanie", airingLayout: "2.01.2006, 15:04", Language: "pl"},
	{Library: "Programas anteriores", DateAired: "Data de exibição", Title: "Título", RecentlyAired: "Exibidos recentemente", Shows: "Programas", ContinueWatching: "Continuar assistindo", airingLayout: "02/01/2006 15:04", Language: "pt-BR"},
	{Library: "Архив передач", DateAired: "Дата эфира", Title: "Название", RecentlyAired: "Недавно в эфире", Shows: "Передачи", ContinueWatching: "Продолжить просмотр", airingLayout: "02.01.2006, 15:04", Language: "ru"},
	{Library: "Programarkiv", DateAired: "Sändningsdatum", Title: "Titel", RecentlyAired: "Nyligen sänt", Shows: "Program", ContinueWatching: "Fortsätt titta", airingLayout: "2006-01-02 15:04", Language: "sv"},
	{Library: "Yayın arşivi", DateAired: "Yayın tarihi", Title: "Başlık", RecentlyAired: "Yakın zamanda yayınlananlar", Shows: "Programlar", ContinueWatching: "İzlemeye devam et", airingLayout: "2.01.2006 15:04", Language: "tr"},
	{Library: "Архів передач", DateAired: "Дата ефіру", Title: "Назва", RecentlyAired: "Нещодавно в ефірі", Shows: "Передачі", ContinueWatching: "Продовжити перегляд", airingLayout: "02.01.2006, 15:04", Language: "uk"},
	{Library: "回看", DateAired: "播出日期", Title: "标题", RecentlyAired: "近期播出", Shows: "节目", ContinueWatching: "继续观看", airingLayout: "2006/1/2 15:04", Language: "zh-CN"},
	{Library: "節目回看", DateAired: "播出日期", Title: "標題", RecentlyAired: "近期播出", Shows: "節目", ContinueWatching: "繼續觀看", airingLayout: "2006/1/2 15:04", Language: "zh-TW"},
}

var catchUpLanguages = func() language.Matcher {
	tags := make([]language.Tag, 0, len(catchUpPresentations))
	for _, p := range catchUpPresentations {
		tags = append(tags, language.MustParse(p.Language))
	}
	return language.NewMatcher(tags)
}()

func CatchUpPresentationFor(raw string) CatchUpPresentation {
	tag, idx := language.MatchStrings(catchUpLanguages, raw)
	p := catchUpPresentations[idx]
	region, _ := tag.Region()
	code := region.String()
	if override := tag.TypeForKey("rg"); len(override) == 6 {
		code = strings.ToUpper(override[:2])
	}
	switch {
	case p.Language == "en-US" && code == "CA":
		p.Language, p.airingLayout = "en-CA", "2006-01-02, 3:04 PM"
	case p.Language == "en-US" && (code == "GB" || code == "AU" || code == "NZ" || code == "IE"):
		p.Language, p.airingLayout = "en-"+code, "02/01/2006, 15:04"
	case p.Language == "fr" && code == "CA":
		p.Language, p.airingLayout = "fr-CA", "2006-01-02 15:04"
	}
	return p
}

func (p CatchUpPresentation) EpisodeTitle(airing LiveTVProgramme) string {
	if strings.TrimSpace(airing.Item.EpisodeTitle) != "" {
		return airing.Item.EpisodeTitle
	}
	return airing.Start.Local().Format(p.airingLayout)
}
