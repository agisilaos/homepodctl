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

func TestLookupDescriptorResults(t *testing.T) {
	for _, tc := range []struct {
		label string
		count int
		data  string
		code  int32
	}{
		{"invalid UTF-8", 1, "\xff", -1700},
		{"not found", 0, "", -1728},
		{"ambiguous", 2, "", -1700},
		{"preserve exact text", 1, "  Νύχτα\t🎵\n", 0},
	} {
		t.Run(tc.label, func(t *testing.T) {
			a := fixtureEvents(tc.count)
			fixtureBytes(a, []byte(tc.data))
			names, status := a.lookupPlaylist("0123456789ABCDEF")
			if status != tc.code || status != 0 && names != nil || status == 0 && (len(names) != 1 || names[0] != tc.data) {
				t.Fatal(names, status)
			}
		})
	}
}
