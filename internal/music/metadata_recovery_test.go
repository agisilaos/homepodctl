package music

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Use numbered requests rather than sleeps to control the response on restart.
func readerFixture(t *testing.T, script string) func(int) {
	t.Helper()
	dir := fakeLibrary(t, script)
	prior := runAppleScriptExec
	t.Cleanup(func() { runAppleScriptExec = prior })
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		t.Error("unexpected AppleScript call")
		return nil, errors.New("unexpected fallback")
	}
	return func(want int) {
		t.Helper()
		starts, err := os.ReadFile(filepath.Join(dir, "starts"))
		if err != nil || len(strings.Fields(string(starts))) != want {
			t.Fatalf("expected %d worker starts, got %q: %v", want, starts, err)
		}
	}
}

func TestCorruptDeviceRecovery(t *testing.T) {
	starts := readerFixture(t, `read -r id
 case "$id" in
 D1) printf '%s %s\n' "$id" '`+strings.Replace(deviceReply, "Desk", "De\xffsk", 1)+`' ;;
 D2) printf '%s %s\n' "$id" '`+deviceReply+`' ;;
 *) exit 1 ;;
 esac`)
	got, err := ListAirPlayDevices(t.Context())
	if err != nil || len(got) != 1 || got[0].Name != "Desk" {
		t.Fatalf("devices: %+v, %v", got, err)
	}
	starts(2)
}

func TestCorruptPlayerRecovery(t *testing.T) {
	starts := readerFixture(t, `while read -r id; do
 case "$id" in
 N1) printf '%s %s\n' "$id" '`+songReply+`' ;;
 N2|N3) printf '%s %s\n' "$id" '`+strings.Replace(stoppedReply, `"Artist":""`, `"Artist":"`+"\xff"+`"`, 1)+`' ;;
 N4) printf '%s %s\n' "$id" '`+stoppedReply+`' ;;
 *) exit 1 ;;
 esac
 done`)
	first, err := GetPlayerDetails(t.Context())
	if err != nil || first.Track.Name == "" {
		t.Fatal(first, err)
	}
	failed, err := GetPlayerDetails(t.Context())
	if err == nil || !strings.Contains(err.Error(), "UTF-8") || failed.Track.Name != "" || failed.PlayerState != "" {
		t.Fatalf("stale player: %+v, %v", failed, err)
	}
	starts(2)
	last, err := GetPlayerDetails(t.Context())
	if err != nil || last.PlayerState != "stopped" || last.Track.Name != "" {
		t.Fatal(last, err)
	}
	starts(3)
}

func TestCorruptPlayerRetrySucceeds(t *testing.T) {
	starts := readerFixture(t, `read -r id
 case "$id" in
 N1) printf '%s %s\n' "$id" '`+strings.Replace(stoppedReply, `"Playlist":""`, `"Playlist":"bad`+"\xff"+`"`, 1)+`' ;;
 N2) printf '%s %s\n' "$id" '`+songReply+`' ;;
 *) exit 1 ;;
 esac`)
	got, err := GetPlayerDetails(t.Context())
	if err != nil || got.PlaylistID != "P" || got.PlayerState != "playing" {
		t.Fatalf("player: %+v, %v", got, err)
	}
	starts(2)
}

func TestPlaylistLookupDiagnostics(t *testing.T) {
	for _, tc := range []struct{ reply, detail string }{
		{`["PRIVATE","other"]`, "got 2"},
		{`[]`, "got 0"},
		{`[null]`, "got null"},
		{`[123]`, "line 1, byte column 4"},
	} {
		t.Run(tc.detail, func(t *testing.T) {
			starts := readerFixture(t, `read -r id
 printf '%s %s\n' "$id" '`+tc.reply+`'`)
			name, err := FindUserPlaylistNameByPersistentID(t.Context(), "0123456789ABCDEF")
			if name != "" || err == nil || !strings.Contains(err.Error(), tc.detail) || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal(name, err)
			}
			var mismatch *json.UnmarshalTypeError
			if tc.reply == "[123]" && !errors.As(err, &mismatch) {
				t.Error("lost type error")
			}
			starts(2)
		})
	}
}
