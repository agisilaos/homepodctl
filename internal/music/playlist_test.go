package music

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func playlistFixture(t testing.TB, rows []UserPlaylist) {
	t.Helper()
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	old := playlistExec
	t.Cleanup(func() { playlistExec = old })
	playlistExec = func(context.Context) ([]byte, error) { return raw, nil }
}

func TestPlaylistQuerySemantics(t *testing.T) {
	rows := []UserPlaylist{
		{PersistentID: "1", Name: "🎵ab c"},
		{PersistentID: "2", Name: "xyzab c"},
		{PersistentID: "3", Name: " AB\u200d\t\u00a0C\ufe0f ", Smart: true},
		{PersistentID: "4", Name: "ab c東", Genius: true},
		{PersistentID: "5", Name: "a🎵b c"},
		{PersistentID: "6", Name: "ab caa"},
	}
	playlistFixture(t, rows)
	got, err := ListUserPlaylists(t.Context(), " AB C ", -1)
	if err != nil || !reflect.DeepEqual(got, []UserPlaylist{rows[0], rows[1], rows[3], rows[5]}) {
		t.Fatalf("literal list: %+v %v", got, err)
	}
	// Prefix ties use rune length, substring offsets use bytes.
	got, err = SearchUserPlaylists(t.Context(), " a\u2060B  C ")
	want := []UserPlaylist{rows[2], rows[3], rows[5], rows[1], rows[0], rows[4]}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("search: %+v %v", got, err)
	}
	for _, q := range []string{"\u200d", "missing"} {
		got, err = SearchUserPlaylists(t.Context(), q)
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("empty search: %+v %v", got, err)
		}
	}
}

func TestPlaylistSearchReadsCurrentLibrary(t *testing.T) {
	for _, id := range []string{"first", "replacement"} {
		rows := []UserPlaylist{{PersistentID: id, Name: "東京 🎵"}}
		playlistFixture(t, rows)
		got, err := SearchUserPlaylists(t.Context(), "東🎵")
		if err != nil || !reflect.DeepEqual(got, rows) {
			t.Fatalf("search: %+v %v", got, err)
		}
	}
}

func BenchmarkPlaylistLibrary(b *testing.B) {
	for _, size := range []int{12, 1000, 10000} {
		rows := make([]UserPlaylist, size)
		names := []string{"Chill Mix", "Morning Chill", "Jazz", "Winddown", "Café 🎵", "Chill\tFocus", "Chill 夜", "Classical"}
		for i := range rows {
			rows[i] = UserPlaylist{PersistentID: fmt.Sprintf("%016X", i), Name: fmt.Sprintf("%s %05d", names[i%len(names)], size-i), Smart: i%3 == 0}
		}
		playlistFixture(b, rows)
		b.Run(fmt.Sprintf("List/%d", size), func(b *testing.B) {
			for b.Loop() {
				got, err := ListUserPlaylists(b.Context(), "", 0)
				if err != nil || len(got) != size {
					b.Fatal(len(got), err)
				}
			}
		})
		b.Run(fmt.Sprintf("Search/%d", size), func(b *testing.B) {
			for b.Loop() {
				got, err := SearchUserPlaylists(b.Context(), "chill")
				if err != nil || len(got) != size/2 {
					b.Fatal(len(got), err)
				}
			}
		})
	}
}
