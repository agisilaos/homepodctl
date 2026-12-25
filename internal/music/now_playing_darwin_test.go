package music

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

// Exercise the fallback's actual error handling and serialization. Substitute
// only the Music property reads so the test never contacts a running player.
func playerFixture(t *testing.T, artist, id string) {
	t.Helper()
	deviceWorker(t, `while read -r r; do echo "$r" '!unsupported'; done`)
	runAppleScriptExec = func(ctx context.Context, script string) ([]byte, error) {
		if strings.Contains(script, "every AirPlay device") {
			return []byte("[]"), nil
		}
		script = strings.NewReplacer(
			`tell application "Music"`, `using terms from application "Music"`, "end tell", "end using terms from",
			"current playlist", "1", "name of pl", `"Mix"`, "persistent ID of pl", `"P"`,
			"current track", "2", "name of tr", `"Song"`, "artist of tr", "my fixtureArtist()",
			"album of tr", `"Album"`, "duration of tr", "42.5", "persistent ID of tr", "my fixtureID()",
			"shuffle enabled", "false", "song repeat", `"off"`, "player state", `"playing"`, "player position", "12.5",
		).Replace(script)
		script += "\nproperty observed : false\non fixtureArtist()\n" + artist + "\nend fixtureArtist\non fixtureID()\n" + id + "\nend fixtureID\n"
		cmd := exec.CommandContext(ctx, "/usr/bin/osascript")
		cmd.Stdin = strings.NewReader(script)
		return cmd.CombinedOutput()
	}
}

func TestFallbackOptionalArtist(t *testing.T) {
	for _, artist := range []string{"error number -1728", "error number -1701", "return missing value"} {
		t.Run(artist, func(t *testing.T) {
			playerFixture(t, artist, `return "T"`)
			v, e := GetNowPlaying(t.Context())
			if e != nil || v.Track != (NowPlayingTrack{Name: "Song", Album: "Album", DurationS: 42.5, PersistentID: "T"}) {
				t.Fatal(v, e)
			}
		})
	}
}

func TestFallbackMediaFailure(t *testing.T) {
	for _, code := range []string{"-609", "-600", "-1743", "-1744", "-1700"} {
		t.Run(code, func(t *testing.T) {
			playerFixture(t, "error number "+code, `return "T"`)
			v, e := GetNowPlaying(t.Context())
			if e == nil || !strings.Contains(e.Error(), code) || v.PlayerState != "" {
				t.Fatal(v, e)
			}
		})
	}
}

func TestFallbackTrackIDTransition(t *testing.T) {
	playerFixture(t, "error number -1728", `
 global observed
 if observed is false then
  set observed to true
  return "T1"
 end if
 return "T2"`)
	v, e := GetNowPlaying(t.Context())
	if e != nil || v.Track.PersistentID != "T2" || v.Track.Name != "Song" {
		t.Fatal(v, e)
	}
}

func TestFallbackRepeatedTrackIDTransitions(t *testing.T) {
	playerFixture(t, "return missing value", `
 global observed
 set observed to not observed
 if observed then return "T1"
 return "T2"`)
	v, e := GetNowPlaying(t.Context())
	if e == nil || !strings.Contains(e.Error(), "Music playback changed during read") || v.PlayerState != "" {
		t.Fatal(v, e)
	}
}
