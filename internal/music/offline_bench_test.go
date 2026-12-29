package music

import (
	"fmt"
	"testing"
)

// Include metadata decoding and ranking, with no live Music reads.
func BenchmarkOfflinePlaylistSearch(b *testing.B) {
	rows := make([]UserPlaylist, 4096)
	for i := range rows {
		rows[i] = UserPlaylist{Name: fmt.Sprintf("Focus %04d", i), PersistentID: fmt.Sprintf("%016X", i)}
	}
	playlistFixture(b, rows)
	for _, tc := range []struct {
		name, query string
		matches     int
	}{
		{"miss", "Jazz", 0}, {"sparse", "4095", 1}, {"dense", "focus", len(rows)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				got, err := SearchUserPlaylists(b.Context(), tc.query)
				if err != nil || len(got) != tc.matches {
					b.Fatal(len(got), err)
				}
			}
		})
	}
}
