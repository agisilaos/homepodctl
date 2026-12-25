package playlisthelper

import "testing"

func TestLookupRequest(t *testing.T) {
	for _, id := range []string{"", "Q", "Q0123456789ABCDEF", "Q0123456789ABCDEF:", "Q0123456789ABCDEF:1:2", "Q0123456789ABCDEF:N1", "Q0123456789abcde:1", "Q0123456789ABCDEG:1", "Q0123456789ABCDE\":1", "DQ0123456789ABCDEF:1", "Q0123456789ABCD_E:1"} {
		if _, ok := parseRequest(id); ok {
			t.Errorf("accepted %q", id)
		}
	}
	for id, want := range map[string]helperRequest{
		"42":                    {operation: listPlaylists},
		"D1":                    {operation: listDevices},
		"N3":                    {operation: nowPlaying},
		"Q0123456789aBcDeF:123": {operation: lookupName, playlistID: "0123456789aBcDeF"},
	} {
		if got, ok := parseRequest(id); !ok || got != want {
			t.Errorf("%q: got %+v, %t", id, got, ok)
		}
	}
}

func TestLookupInvalidUTF8(t *testing.T) {
	a := appleEvents{
		build:   func(uint32, uint32, uint32, string, int, int16, int32, *aeDesc, uintptr, string) int32 { return 0 },
		send:    func(*aeDesc, *aeDesc, int32, int) int32 { return 0 },
		dispose: func(*aeDesc) int16 { return 0 },
		param: func(_ *aeDesc, key, _ uint32, _ *aeDesc) int16 {
			if key == fourCC("errn") {
				return -1701
			}
			return 0
		},
		count: func(_ *aeDesc, n *int) int16 { *n = 1; return 0 },
		nth:   func(*aeDesc, int, uint32, *uint32, *aeDesc) int16 { return 0 },
		size:  func(*aeDesc) int { return 1 },
		data:  func(_ *aeDesc, b *byte, _ int) int16 { *b = 0xff; return 0 },
	}
	names, status := a.lookupPlaylist("0123456789ABCDEF")
	if names != nil || status != -1700 {
		t.Fatalf("invalid text should trigger fallback, got %q (%d)", names, status)
	}
}
