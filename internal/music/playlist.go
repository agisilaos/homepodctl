package music

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const playlistJSONHandler = `
use framework "Foundation"
use scripting additions

on playlistColumns(ids, titles, smartFlags, geniusFlags, finalIDs)
 set n to count ids
 if ids is not equal to finalIDs or (count titles) is not n or (count smartFlags) is not n or (count geniusFlags) is not n then error "Playlist library changed during read"
 set playlistRecords to current application's NSMutableArray's array()
 repeat with i from 1 to n
  set row to {item i of ids, item i of titles, item i of smartFlags, item i of geniusFlags}
  set playlistRecord to current application's NSDictionary's dictionaryWithObjects:(contents of row) forKeys:{"persistentID", "name", "smart", "genius"}
  playlistRecords's addObject:playlistRecord
 end repeat
 set jsonData to current application's NSJSONSerialization's dataWithJSONObject:(playlistRecords) |options|:0 |error|:(missing value)
 if jsonData is missing value then error "Could not serialize playlist metadata"
 return (current application's NSString's alloc()'s initWithData:jsonData encoding:(current application's NSUTF8StringEncoding)) as text
end playlistColumns
`

// When AppleScript launches Music, verify the bulk columns still refer to the same IDs.
const playlistScript = playlistJSONHandler + `
tell application "Music"
 set {ids, titles, smartFlags, geniusFlags} to get {persistent ID, name, smart, genius} of every user playlist
 set finalIDs to get persistent ID of every user playlist
end tell
return playlistColumns(ids, titles, smartFlags, geniusFlags, finalIDs)
`

type playlistRecord = struct {
	PersistentID *string `json:"persistentID"`
	Name         *string `json:"name"`
	Smart        *bool   `json:"smart"`
	Genius       *bool   `json:"genius"`
}

func playlistFromRecord(p playlistRecord) UserPlaylist {
	return UserPlaylist{PersistentID: *p.PersistentID, Name: *p.Name, Smart: *p.Smart, Genius: *p.Genius}
}

func readPlaylistRecords(ctx context.Context) ([]playlistRecord, error) {
	out, err := runMusicRead(ctx, playlistExec)
	if err != nil {
		return nil, err
	}
	return decodePlaylistRecords(out)
}

func decodePlaylistRecords(out []byte) ([]playlistRecord, error) {
	var records []playlistRecord
	if err := decodeMetadata(out, &records); err != nil {
		return nil, fmt.Errorf("decode playlist metadata: %w", err)
	}
	if records == nil {
		return nil, fmt.Errorf("playlist metadata must be an array")
	}
	// Validate the complete response before applying query or limit.
	for i, p := range records {
		if field := firstMissing(
			metadataField{"persistentID", p.PersistentID == nil}, metadataField{"name", p.Name == nil},
			metadataField{"smart", p.Smart == nil}, metadataField{"genius", p.Genius == nil},
		); field != "" {
			return nil, fmt.Errorf("playlist metadata record %d: missing %s", i+1, field)
		}
		if strings.TrimSpace(*p.PersistentID) == "" {
			return nil, fmt.Errorf("playlist metadata record %d: blank persistentID", i+1)
		}
	}
	return records, nil
}

func ListUserPlaylists(ctx context.Context, query string, limit int) ([]UserPlaylist, error) {
	needle := strings.ToLower(strings.TrimSpace(query))
	records, err := readPlaylistRecords(ctx)
	if err != nil {
		return nil, err
	}
	capacity := len(records)
	if limit > 0 {
		capacity = min(limit, capacity)
	}
	if needle != "" {
		capacity = 0
	}
	playlists := make([]UserPlaylist, 0, capacity)
	for _, p := range records {
		if needle != "" && !strings.Contains(strings.ToLower(*p.Name), needle) {
			continue
		}
		playlists = append(playlists, playlistFromRecord(p))
		if limit > 0 && len(playlists) >= limit {
			break
		}
	}
	return playlists, nil
}

// SearchUserPlaylists returns fuzzy matches in best-first order.
func SearchUserPlaylists(ctx context.Context, query string) ([]UserPlaylist, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("query is required")
	}
	records, err := readPlaylistRecords(ctx)
	if err != nil {
		return nil, err
	}

	return rankPlaylists(records, strings.ToLower(canonicalizeName(query))), nil
}

// rankPlaylists expects validated records and a normalized target.
func rankPlaylists(records []playlistRecord, target string) []UserPlaylist {
	if target == "" {
		return []UserPlaylist{}
	}
	type match struct {
		index, score, length int
		name                 string
	}
	var matches []match
	for i, p := range records {
		canonical := canonicalizeName(*p.Name)
		lower := strings.ToLower(canonical)
		score := scoreMatch(target, lower)
		if score == 0 {
			continue
		}
		// The final tie breaker uses the original spacing and joiners.
		name := lower
		if canonical != *p.Name {
			name = strings.ToLower(*p.Name)
		}
		if matches == nil {
			matches = make([]match, 0, len(records))
		}
		matches = append(matches, match{i, score, utf8.RuneCountInString(canonical), name})
	}
	slices.SortFunc(matches, func(a, b match) int {
		if a.score != b.score {
			return cmp.Compare(b.score, a.score)
		}
		if a.length != b.length {
			return cmp.Compare(a.length, b.length)
		}
		if order := strings.Compare(a.name, b.name); order != 0 {
			return order
		}
		return cmp.Compare(a.index, b.index)
	})
	out := make([]UserPlaylist, len(matches))
	for i, m := range matches {
		out[i] = playlistFromRecord(records[m.index])
	}
	return out
}

// Return the original string if its spacing and presentation need no changes.
func canonicalizeName(s string) string {
	s = strings.TrimSpace(s)
	previousSpace := false
	for _, r := range s {
		if ignoredPresentation(r) || r == utf8.RuneError || (unicode.IsSpace(r) && (r != ' ' || previousSpace)) {
			return normalizeSpacing(s)
		}
		previousSpace = r == ' '
	}
	return s
}

func ignoredPresentation(r rune) bool {
	// Emoji variation selectors, zero-width joiner and word joiner.
	return r == 0xFE0E || r == 0xFE0F || r == 0x200D || r == 0x2060
}

func normalizeSpacing(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	pendingSpace := false
	for _, r := range s {
		switch {
		case ignoredPresentation(r):
			continue
		case unicode.IsSpace(r):
			pendingSpace = b.Len() > 0
		default:
			if pendingSpace {
				b.WriteByte(' ')
				pendingSpace = false
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// The query length is constant across the result set and cannot affect rank.
func scoreMatch(query, candidate string) int {
	if query == "" || candidate == "" {
		return 0
	}
	if candidate == query {
		return 3000
	}
	if i := strings.Index(candidate, query); i == 0 {
		return 2000
	} else if i > 0 {
		return 1200 - min(i, 50)
	}
	next, size := utf8.DecodeRuneInString(query)
	for _, r := range candidate {
		if r == next {
			query = query[size:]
			if query == "" {
				return 800
			}
			next, size = utf8.DecodeRuneInString(query)
		}
	}
	return 0
}
