# Owner API for manual titles

Routes below are relative to `/ether/api`. All require an owner session. Send
`X-Ether-Request: 1` with every mutation and use `Content-Type: application/json`
for JSON bodies. Title keys are decimal strings.

| Method and path | Request and response |
| --- | --- |
| `POST /metadata/manual-titles/link-preview` | Accepts `{url}` and returns a draft for review. |
| `POST /metadata/manual-titles` | Create a movie, other video or show with its seasons and episodes. Returns a title card with status 201. |
| `GET /metadata/manual-titles` | List titles with `list=manual\|edited\|suggestions` and optional `after`. Returns `{items, next?}`. Edited cards include `locked`. Suggested cards include `match` with `source` and `providerId`. |
| `GET /catalog/title/{key}/edits` | Read editable `fields`, the `locked` field names, `type` and the optional `manualType`. Accepts episode keys. |
| `PATCH /catalog/title/{key}/edits` | Accepts `{fields?, reset?, resetAll?}`. Returns the same representation as GET. |
| `GET /catalog/title/{key}/manual-hierarchy` | Read the assigned child keys of a manual show. Returns entries with `key`, `season` and, for episode rows, `episode`. |
| `POST /metadata/manual-episodes/preview` | Accepts an array of up to 32 granted file sources. Returns proposed episode fields with `season` and `source`. An unresolved episode number is zero and requires review. |
| `GET /metadata/manual-nfo` | Read a draft from one sidecar selection with `plugin`, `root`, `path` and optional `directory=true`. Returns `{fields, artwork?, match?}`. Add `artwork=poster\|backdrop` to read an available local image. |
| `GET /metadata/manual-files` | List granted hosted plugin folders. With `plugin`, `root`, optional `path` and optional `cursor`, returns a bounded `{items,next?}` file page. |
| `GET /metadata/manual-files/matches` | Search a movie metadata provider using `q`, optional `year` and `source`. |
| `PUT /metadata/manual-files/match` | Attach `{file, source, providerId}` to the selected provider title. Returns `{key}`. |
| `POST /catalog/title/{key}/manual-artwork/{kind}` | Save `poster`, `backdrop` or `logo` for a manual title, or `still` for an episode. Send a same-origin `application/octet-stream` body or pass an image URL as the `url` query parameter. Returns 204. |
| `GET /catalog/title/{key}/manual-artwork/{kind}` | Read the saved image with owner authentication. |
| `PUT /catalog/title/{key}/match` | Apply the existing Fix match operation to a provider or manual title with `{source, providerId}`. Returns `{key}`. |

The create body requires `type` (`movie`, `other` or `show`) and `title`. Optional
fields are `originalTitle`, `year`, `releaseDate` (YYYY-MM-DD), `summary`,
`runtimeMinutes`, `language`, `genres`, `contentRating`, `rating` (0–10), `studios`, `tags`, `cast`
(a list of names), `collections` (shared collection IDs), `ids`
(`imdb`, `tmdb`, `tvdb`), `libraryId`, `searchTerms`, and `source`.
A source has `plugin` (the installed plugin ID), `kind` (`file` or `lazy`),
and `ref` (a granted path or a plugin stream ID). The release date takes
precedence over the year when supplied. An empty rating becomes `Unrated`.
An empty `searchTerms` disables release search.

A show accepts `seasons` with `number`, `title` and `episodes`. Each episode
accepts `number`, `title`, optional `airDate` (YYYY-MM-DD), `summary`,
`runtimeMinutes`, `ids` and a file `source`. Undated manual episodes are
released immediately. Season 0 holds specials. Create accepts up to 100
seasons and 500 episodes in one transaction. Attach files to episode rows.
Season posters and episode stills can be saved using the child keys.

The NFO reader accepts Kodi and Jellyfin XML up to 256 KiB, rejects DOCTYPE
and other XML directives, and constrains sidecar reads to the selected
grant. It uses the named media sidecar, `tvshow.nfo` or `movie.nfo` and
looks only for `poster.jpg`, `folder.jpg` and `fanart.jpg` for artwork.
Ether uses the local artwork files and ignores NFO art URLs. A matched show can be
selected through `PUT /metadata/manual-files/match` with
`{source, providerId, type: "show", seasons}`. Episode files attach at
the reviewed coordinates. Fix match on a saved manual show transfers the
watch state and files at matched episode coordinates. It rejects an
incomplete mapping to preserve existing history and attachments.

Edits support `title`, `originalTitle`, `summary`, `year`, `releaseDate`,
`runtimeMinutes`, `language`, `genres`, and `contentRating`, plus
`searchTerms` on manual titles. Setting a field creates or replaces its lock.
`reset` takes field names and restores their latest source values.
`resetAll` clears the title's locks. A manual title resets to the value
supplied at creation. Episodes support `title`, `summary`, `releaseDate`
and `runtimeMinutes`. Uploading an episode still locks `stillImage`
and resetting it restores the source artwork. To record the initial still
for a manual episode, upload the binary with `?initial=1`. Manual episodes also
support `season` and `episode` edits. Moving an episode to an existing
season or changing its number preserves its key and watch state.

Manual keys, source references, locks and manual artwork are part of the
database backup. Manual shows use the existing catalogue identity,
episode order, source, lock and artwork tables in SQLite and PostgreSQL.
Phase 2 uses the same backup and restore process as phase 1.

A file cursor is node-local and expires after inactivity. Reopen a folder to
restart its listing. Suggested matches make at most three title lookups per
page using the normal TMDB request budget. Artwork accepts JPEG, PNG and WebP
up to 15 MiB and uses Ether's untrusted-image fetcher for URLs.

The link preview returns `{fields, artworkUrl?, ai}`. Fields are a partial
create body containing only title metadata and external IDs. The `ai` value
is `used`, `unconfigured`, or `unavailable`. The latter two return any
structured metadata Ether found on the page. HTTP(S) pages and each redirect
must resolve to public addresses. The page request has a 12-second timeout
and accepts up to 2 MiB of HTML. Ether sends bounded page text and structured
metadata to the configured model in a tool-free completion with a separate
30-second deadline. The preview performs no catalogue writes or artwork
downloads. The console submits the selected artwork through the existing
manual artwork endpoint when the owner creates the title.

The Create title drawer offers **Fill from a link** for movies, other videos
and shows. It applies reviewed fields to the current title type and leaves
any seasons and episodes in place. Use the **Episodes** tab or **Generate
from files** to add episodes. When the drawer is opened from a file or
folder, **Import NFO** is available in the same action row. NFO import
can populate show details and episode rows from the sidecar.
