package main

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/music"
)

// Keep a straightforward reference for the ordering used by setup's JSON
// and suggested commands. Equal names and IDs retain discovery order.
func sortedSuggestions(rows []music.UserPlaylist) []music.UserPlaylist {
	valid := make([]music.UserPlaylist, 0, len(rows))
	for _, p := range rows {
		if usableSetupPlaylist(p) {
			valid = append(valid, p)
		}
	}
	slices.SortStableFunc(valid, func(a, b music.UserPlaylist) int {
		return cmp.Or(
			strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			strings.Compare(a.Name, b.Name),
			strings.Compare(a.PersistentID, b.PersistentID),
		)
	})
	return valid[:min(3, len(valid))]
}

func TestSetupPlaylistSuggestionsKeepFirstThreeTies(t *testing.T) {
	rows := []music.UserPlaylist{
		{Name: "Mix", PersistentID: "a", Smart: true},
		{Name: "Mix", PersistentID: "a", Genius: true},
		{Name: "Mix", PersistentID: "a"},
		{Name: "Mix", PersistentID: "a", Smart: true, Genius: true},
	}
	if got := setupPlaylistSuggestions(rows); !slices.Equal(got, rows[:3]) {
		t.Fatalf("got %+v, want the first three records", got)
	}
}

func TestSetupPlaylistSuggestionsMatchStableSort(t *testing.T) {
	r := rand.New(rand.NewPCG(147, 154))
	names := []string{
		"", " ", "a", "ABC", "A", "aBC", "ABC",
		"K", "K", "Σ", "ς", "Σσ", "\xff", "東京", " 🎵", "\t", "İ", "i", "ii", "É", "é", "\u2002", "éã", "❤️", "Ä", "Å",
		"\xc3", "\xc3a", "\xc3B", "ABC\x00", "abCz",
	}
	ids := []string{"", " ", "a", "ABC", "A", "aBC"}
	for n := 0; n < 1000; n++ {
		rows := make([]music.UserPlaylist, r.IntN(32))
		for i := range rows {
			rows[i] = music.UserPlaylist{
				Name: names[r.IntN(len(names))], PersistentID: ids[r.IntN(len(ids))],
				Smart: r.IntN(2) == 0, Genius: r.IntN(2) == 0,
			}
		}
		original := slices.Clone(rows)
		want := sortedSuggestions(rows)
		got := setupPlaylistSuggestions(rows)
		if got == nil || !slices.Equal(want, got) || !slices.Equal(original, rows) {
			t.Fatalf("case %d: input=%+v, got %+v, want %+v", n, original, got, want)
		}
	}
}

func setupPlaylistFixture(size int) []music.UserPlaylist {
	// Match BenchmarkPlaylistLibrary's names and descending numeric suffixes.
	names := []string{"Chill Mix", "Morning Chill", "Jazz", "Winddown", "Café 🎵", "Chill\tFocus", "Chill 夜", "Classical"}
	rows := make([]music.UserPlaylist, size)
	for i := range rows {
		rows[i] = music.UserPlaylist{
			PersistentID: fmt.Sprintf("%016X", i),
			Name:         fmt.Sprintf("%s %05d", names[i%len(names)], size-i),
			Smart:        i%3 == 0,
		}
	}
	return rows
}

func shuffleSetupPlaylists(rows []music.UserPlaylist) {
	rand.New(rand.NewPCG(1234, 5678)).Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
}

func BenchmarkSetupPlaylistSuggestions(b *testing.B) {
	for _, size := range []int{12, 1000, 10000} {
		rows := setupPlaylistFixture(size)
		for _, order := range []string{"original", "shuffled"} {
			if order == "shuffled" {
				shuffleSetupPlaylists(rows)
			}
			want := sortedSuggestions(rows)
			b.Run(fmt.Sprintf("%d/%s", size, order), func(b *testing.B) {
				b.ReportAllocs()
				var got []music.UserPlaylist
				for b.Loop() {
					got = setupPlaylistSuggestions(rows)
				}
				if !slices.Equal(got, want) {
					b.Fatalf("got %+v, want %+v", got, want)
				}
			})
		}
	}
}
