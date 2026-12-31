package main

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/music"
)

func FuzzSetupPlaylistPage(f *testing.F) {
	f.Add("Mix|MIX|miX|other|Mix 1|Mix 2", "mix", byte(46))
	f.Add("月|夜月|夜| |月|月", "月", byte(42))
	f.Add("Jazz|a|Mix", "absent", byte(4))
	f.Add("İ|I|𝄞|i", "I", byte(1))
	f.Fuzz(func(t *testing.T, data, query string, size byte) {
		query = strings.TrimSpace(query)
		if query == "" || len(data)+len(query) > 2048 {
			return
		}
		names := strings.SplitN(data, "|", 48)
		rows := make([]music.UserPlaylist, int(size)%49)
		for i := range rows {
			id := strconv.Itoa(i % 3)
			if i%17 == 16 {
				id = " "
			}
			rows[i] = music.UserPlaylist{Name: names[i%len(names)], PersistentID: id, Smart: i%2 == 0, Genius: i%5 == 0}
		}
		before := slices.Clone(rows)
		var ordered []music.UserPlaylist
		for _, p := range rows {
			if strings.TrimSpace(p.Name) != "" && strings.TrimSpace(p.PersistentID) != "" {
				ordered = append(ordered, p)
			}
		}
		// Suggestions preserve discovery order on ties. The picker follows the
		// original full-library unstable sort even when only a page is visible.
		original := slices.Clone(ordered)
		sort.SliceStable(ordered, referencePlaylistOrder(ordered))
		if got := setupPlaylistSuggestions(rows); !slices.Equal(got, ordered[:min(len(ordered), 3)]) {
			t.Fatalf("suggestions: %v, full library: %v", got, ordered)
		}
		ordered = original
		sort.Slice(ordered, referencePlaylistOrder(ordered))
		var want []music.UserPlaylist
		for _, p := range ordered {
			if strings.Contains(strings.ToLower(p.Name), strings.ToLower(query)) {
				want = append(want, p)
			}
		}
		got, total := setupPlaylistMatches(rows, query)
		if total != len(want) || len(got) != min(len(want), 20) {
			t.Fatalf("page %d/%d, expected %d matches", len(got), total, len(want))
		}
		sources := make(map[*music.UserPlaylist]bool, len(rows))
		for i := range rows {
			sources[&rows[i]] = true
		}
		for i, p := range got {
			if p == nil || *p != want[i] {
				t.Fatalf("choice %d: %v, want %v", i, p, want[i])
			}
			if !sources[p] {
				t.Fatalf("choice %d is not from input", i)
			}
		}
		if !slices.Equal(rows, before) {
			t.Fatal("modified input")
		}
	})
}
