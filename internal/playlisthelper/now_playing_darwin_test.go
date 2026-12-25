package playlisthelper

import "testing"

func TestPlayerTransitionDuringRead(t *testing.T) {
	for _, tc := range []struct {
		label         string
		before, after mediaInfo
	}{
		{"track ID", mediaInfo{Name: "Same", TrackID: "T1"}, mediaInfo{Name: "Same", TrackID: "T2"}},
		{"playlist ID", mediaInfo{Playlist: "Same", PlaylistID: "P1", TrackID: "T"}, mediaInfo{Playlist: "Same", PlaylistID: "P2", TrackID: "T"}},
		{"stream without IDs", mediaInfo{Name: "old"}, mediaInfo{Name: "new"}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			calls := 0
			read := func() (mediaInfo, int32) {
				calls++
				if calls == 1 {
					return tc.before, 0
				}
				return tc.after, 0
			}
			controls := 0
			got, code := readPlayer(read, func() (playerControls, int32) {
				controls++
				return playerControls{Position: float64(controls)}, 0
			})
			if code != 0 || len(got) != 1 || got[0].mediaInfo != tc.after || got[0].Position != 2 || calls != 4 {
				t.Fatal(got, code, calls)
			}
		})
	}
}

func TestPlayerUnstableReadIsBounded(t *testing.T) {
	calls := 0
	got, code := readPlayer(func() (mediaInfo, int32) { calls++; return mediaInfo{Duration: float64(calls)}, 0 }, func() (playerControls, int32) { return playerControls{}, 0 })
	if code == 0 || got != nil || calls != 4 {
		t.Fatal(got, code, calls)
	}
}

func TestPlayerOptionalMetadata(t *testing.T) {
	var info mediaInfo
	e := decodeTrack(&info, func(key, kind string) ([]byte, int16) {
		switch key {
		case "pnam":
			return []byte("One\tTwo"), 0
		case "pPIS":
			return []byte("ID"), 0
		default:
			return nil, -1701
		}
	})
	if e != 0 || info != (mediaInfo{Name: "One\tTwo", TrackID: "ID"}) {
		t.Fatal(info, e)
	}
	if code := decodeTrack(&info, func(string, string) ([]byte, int16) { return nil, -1743 }); code != -1743 {
		t.Fatal(code)
	}
}
