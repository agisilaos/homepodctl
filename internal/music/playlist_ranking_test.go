package music

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestPlaylistDecodeLocation(t *testing.T) {
	old := playlistExec
	t.Cleanup(func() { playlistExec = old })
	playlistExec = func(context.Context) ([]byte, error) { return []byte("[\n  !]"), nil }
	var syntax *json.SyntaxError
	if _, err := ListUserPlaylists(t.Context(), "", 0); !errors.As(err, &syntax) || !strings.Contains(err.Error(), "line 2, byte column 3") {
		t.Fatalf("syntax: %v", err)
	}
	playlistExec = func(context.Context) ([]byte, error) { return []byte("[\n{\"name\":1}]"), nil }
	var mismatch *json.UnmarshalTypeError
	if _, err := SearchUserPlaylists(t.Context(), "name"); !errors.As(err, &mismatch) || !strings.Contains(err.Error(), "line 2, byte column 9") {
		t.Fatalf("type: %v", err)
	}
}

func TestSearchValidatesAllRecords(t *testing.T) {
	old := playlistExec
	t.Cleanup(func() { playlistExec = old })
	playlistExec = func(context.Context) ([]byte, error) {
		return []byte(`[{"persistentID":"a","name":"Hit","smart":true,"genius":false},{}]`), nil
	}
	for _, q := range []string{"Hit", "\ufe0f"} {
		if got, err := SearchUserPlaylists(t.Context(), q); err == nil || !strings.Contains(err.Error(), "record 2") || got != nil {
			t.Errorf("%q: %v, %v", q, got, err)
		}
	}
	failure := errors.New("library unavailable")
	playlistExec = func(context.Context) ([]byte, error) { return nil, failure }
	if _, err := SearchUserPlaylists(t.Context(), "\u200d"); !errors.Is(err, failure) {
		t.Fatalf("read: %v", err)
	}
}

func TestSearchRankBoundaries(t *testing.T) {
	for _, tc := range []struct {
		query string
		names []string
		want  []int
	}{
		{"hit", []string{strings.Repeat("x", 50) + "hit!!!", strings.Repeat("x", 51) + "hit", strings.Repeat("x", 49) + "hit!!!!!!!"}, []int{2, 1, 0}},
		{"a b", []string{"a  b", "A\tB", "a\u200d b", "A  B"}, []int{1, 0, 3, 2}},
		{"aa", []string{"a", "A x A", "aa"}, []int{2, 1}},
		{"月星", []string{"星と月", "月と星", "月星"}, []int{2, 1}},
	} {
		t.Run(tc.query, func(t *testing.T) {
			rows := make([]UserPlaylist, len(tc.names))
			for i, name := range tc.names {
				rows[i] = UserPlaylist{Name: name, PersistentID: fmt.Sprintf(" %d ", i), Smart: i%2 == 0, Genius: i%2 == 1}
			}
			playlistFixture(t, rows)
			got, err := SearchUserPlaylists(t.Context(), tc.query)
			var want []UserPlaylist
			for _, i := range tc.want {
				want = append(want, rows[i])
			}
			if err != nil || !slices.Equal(got, want) {
				t.Fatalf("got %+v (%v), want %+v", got, err, want)
			}
		})
	}
}

func referenceName(name string) string {
	clean := strings.NewReplacer("\u200d", "", "\u2060", "", "\ufe0e", "", "\ufe0f", "").Replace(name)
	return strings.ToLower(strings.Join(strings.Fields(clean), " "))
}

// Use stable sorting and separate match classes as an independent reference.
func referenceRanking(rows []UserPlaylist, q string) []UserPlaylist {
	target := referenceName(q)
	if target == "" {
		return nil
	}
	type rank struct {
		row                   UserPlaylist
		class, offset, length int
	}
	var ranked []rank
	for _, row := range rows {
		name := referenceName(row.Name)
		item := rank{row: row, length: len([]rune(name))}
		switch {
		case name == target:
		case strings.HasPrefix(name, target):
			item.class = 1
		case strings.Contains(name, target):
			item.class = 2
			item.offset = min(50, strings.Index(name, target))
		default:
			rest := name
			for _, r := range target {
				_, tail, found := strings.Cut(rest, string(r))
				if !found {
					item.class = -1
					break
				}
				rest = tail
			}
			if item.class < 0 {
				continue
			}
			item.class = 3
		}
		ranked = append(ranked, item)
	}
	slices.SortStableFunc(ranked, func(a, b rank) int {
		if a.class != b.class {
			return a.class - b.class
		}
		if a.offset != b.offset {
			return a.offset - b.offset
		}
		if a.length != b.length {
			return a.length - b.length
		}
		return strings.Compare(strings.ToLower(a.row.Name), strings.ToLower(b.row.Name))
	})
	out := make([]UserPlaylist, len(ranked))
	for i, r := range ranked {
		out[i] = r.row
	}
	return out
}

func TestSearchRankingReference(t *testing.T) {
	rows := []UserPlaylist{}
	for i, name := range []string{"Πρωί", "aπ", "A\tπ", "a   π", "aπ★", "aπabc", "Aπ", "π\u2060A", "★\ufe0f Mix", "A 🐈 π", "月光", "月\u200d 光", "STAR", "🎵 Aπ"} {
		rows = append(rows, UserPlaylist{Name: name, PersistentID: fmt.Sprint(i)})
	}
	playlistFixture(t, rows)
	for _, q := range []string{" aπ ", "a π", "Π", "πa", "★mix", "月光", "A", "m", "a🐈", "aπa", "z"} {
		want := referenceRanking(rows, q)
		got, err := SearchUserPlaylists(t.Context(), q)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("%q: got %v (%v), want %v", q, got, err, want)
		}
	}
}
