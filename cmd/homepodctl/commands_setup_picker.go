package main

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/agisilaos/homepodctl/internal/music"
)

const setupPlaylistLimit = 20

// Count every usable match, keeping only the page the picker can display.
func setupPlaylistMatches(rows []music.UserPlaylist, query string) ([]*music.UserPlaylist, int) {
	needle := newPlaylistQuery(query)
	matches := make([]*music.UserPlaylist, 0, setupPlaylistLimit)
	count := 0
	for i := len(rows) - 1; i >= 0; i-- {
		p := &rows[i]
		// A nonblank query cannot match a whitespace-only name.
		if !needle.contains(p.Name) || strings.TrimSpace(p.PersistentID) == "" {
			continue
		}
		count++
		if len(matches) == setupPlaylistLimit && suggestionAfter(p, matches[setupPlaylistLimit-1]) {
			continue
		}
		pos := min(len(matches), setupPlaylistLimit-1)
		for pos > 0 && !suggestionAfter(p, matches[pos-1]) {
			pos--
		}
		if pos < len(matches) {
			other := matches[pos]
			if other.Name == p.Name && other.PersistentID == p.PersistentID && *other != *p {
				return sortedPlaylistMatches(rows, &needle)
			}
		}
		if len(matches) < setupPlaylistLimit {
			matches = matches[:len(matches)+1]
		}
		copy(matches[pos+1:], matches[pos:])
		matches[pos] = p
	}
	return matches, count
}

// The original unstable sort can reorder exact name/ID ties. When flags
// differ, reproduce that ordering so the selected record keeps its metadata.
func sortedPlaylistMatches(rows []music.UserPlaylist, needle *playlistQuery) ([]*music.UserPlaylist, int) {
	ordered := make([]*music.UserPlaylist, 0, len(rows))
	for i := range rows {
		if usableSetupPlaylist(rows[i]) {
			ordered = append(ordered, &rows[i])
		}
	}
	sort.Slice(ordered, func(i, j int) bool { return suggestionAfter(ordered[j], ordered[i]) })
	matches := ordered[:0]
	for _, p := range ordered {
		if needle.contains(p.Name) {
			matches = append(matches, p)
		}
	}
	return matches[:min(len(matches), setupPlaylistLimit)], len(matches)
}

// Use a Horspool skip table for short queries. Each ASCII byte tells us
// how many runes must follow its last occurrence in a match. Each rune
// needs at least one input byte, so the distance is safe even in UTF-8.
type playlistQuery struct {
	text  string
	skip  [256]byte
	width int
}

func newPlaylistQuery(text string) playlistQuery {
	q := playlistQuery{text: strings.ToLower(text)}
	q.width = utf8.RuneCountInString(q.text)
	if q.width > 255 {
		q.width = 0 // The byte-sized skip table cannot represent this query.
		return q
	}
	for c := 0; c < utf8.RuneSelf; c++ {
		q.skip[c] = byte(q.width)
	}
	remaining := q.width
	for _, r := range q.text {
		remaining--
		if r < utf8.RuneSelf {
			q.skip[r] = byte(remaining)
			if r >= 'a' && r <= 'z' {
				q.skip[r-('a'-'A')] = byte(remaining)
			}
		}
	}
	return q
}

func (q *playlistQuery) contains(name string) bool {
	n := q.width
	if n == 0 {
		return q.containsUnicode(name)
	}
	for end := n - 1; end < len(name); {
		step := q.skip[name[end]]
		if step != 0 {
			end += int(step)
			continue
		}
		if n != len(q.text) {
			// The possible match involves a non-ASCII query.
			return q.containsUnicode(name)
		}
		if name[end] >= utf8.RuneSelf {
			// A partial rune cannot end a match. A complete rune might
			// lowercase to ASCII (e.g. the Kelvin sign becomes "k").
			r, _ := utf8.DecodeLastRuneInString(name[:end+1])
			if r == utf8.RuneError {
				end++
				continue
			}
			if unicode.ToLower(r) < utf8.RuneSelf {
				return q.containsUnicode(name)
			}
			end += n
			continue
		}
		j := n - 2
		for ; j >= 0; j-- {
			c := name[end-n+1+j]
			if c >= utf8.RuneSelf {
				return q.containsUnicode(name)
			}
			if lowerASCII(c) != q.text[j] {
				break
			}
		}
		if j < 0 {
			return true
		}
		end++
	}
	return false
}

func (q *playlistQuery) containsUnicode(name string) bool {
	return strings.Contains(strings.ToLower(name), q.text)
}
