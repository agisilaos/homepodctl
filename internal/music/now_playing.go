package music

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/agisilaos/homepodctl/internal/inputdiag"
)

// GetPlayerDetails reads Music playback without enumerating AirPlay devices.
// Outputs is nil because the route was not observed.
func GetPlayerDetails(ctx context.Context) (NowPlaying, error) {
	return getNowPlayingDetails(ctx)
}

func getNowPlayingDetails(ctx context.Context) (NowPlaying, error) {
	var current NowPlaying
	_, err := runMusicRead(ctx, func(ctx context.Context) ([]byte, error) {
		return musicReader.read(ctx, readRequest{operation: readPlayer}, func(payload []byte) error {
			var err error
			current, err = decodeNowPlaying(payload)
			if err != nil {
				return err
			}
			if !knownPlayerState(current.PlayerState) {
				return errors.New("unknown native player state")
			}
			switch current.SongRepeat {
			case "off", "one", "all":
				return nil
			default:
				return errors.New("unknown native repeat mode")
			}
		})
	})
	if errors.Is(err, errUseScript) {
		raw, e := runMusicRead(ctx, func(ctx context.Context) ([]byte, error) { return readScript(ctx, nowPlayingScript) })
		if e != nil {
			return NowPlaying{}, e
		}
		current, e = decodePlayerScript(raw)
		if e != nil {
			return NowPlaying{}, &ScriptError{Err: e}
		}
		return current, nil
	}
	if err != nil {
		return NowPlaying{}, err
	}
	return current, nil
}

func knownPlayerState(state string) bool {
	switch state {
	case "playing", "stopped", "paused", "fast forwarding", "rewinding":
		return true
	}
	return false
}

// Custom osascript runners may report just the controls or the original eleven columns.
// Only accept unambiguous rows. Our own script always emits structured JSON.
func decodePlayerScript(raw []byte) (NowPlaying, error) {
	text := strings.TrimRight(string(raw), "\r\n")
	if strings.HasPrefix(strings.TrimSpace(text), "[") {
		return decodeNowPlaying(raw)
	}
	if err := inputdiag.UTF8(raw); err != nil {
		return NowPlaying{}, fmt.Errorf("player metadata from osascript: %w", err)
	}
	parts := strings.SplitN(text, "\t", 12)
	if len(parts) > 11 {
		return NowPlaying{}, errors.New("invalid player metadata from osascript: more than 11 columns")
	}
	if len(parts) <= 4 && knownPlayerState(strings.TrimSpace(parts[0])) {
		parts = append(parts, make([]string, 11-len(parts))...)
	}
	if len(parts) != 11 {
		return NowPlaying{}, fmt.Errorf("invalid player metadata from osascript: got %d columns", len(parts))
	}
	if strings.TrimSpace(parts[0]) == "" {
		return NowPlaying{}, errors.New("invalid player metadata from osascript")
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return NowPlaying{
		PlayerState:     parts[0],
		PlayerPositionS: parseFloatLoose(parts[1]),
		ShuffleEnabled:  parseBool(parts[2]),
		SongRepeat:      parts[3],
		PlaylistName:    parts[4],
		PlaylistID:      parts[5],
		Track: NowPlayingTrack{
			Name:         parts[6],
			Artist:       parts[7],
			Album:        parts[8],
			DurationS:    parseFloatLoose(parts[9]),
			PersistentID: parts[10],
		},
	}, nil
}

func decodeNowPlaying(raw []byte) (NowPlaying, error) {
	// Both readers send explicit empty fields when no track or playlist exists.
	// A missing field instead indicates an incomplete response.
	var rows []struct {
		State, Repeat, Playlist, PlaylistID, Name, Artist, Album, TrackID *string
		Position, Duration                                                *float64
		Shuffle                                                           *bool
	}
	if err := decodeMetadata(raw, &rows); err != nil {
		return NowPlaying{}, fmt.Errorf("decode Now Playing metadata: %w", err)
	}
	if len(rows) != 1 {
		return NowPlaying{}, fmt.Errorf("expected one Now Playing record, got %d", len(rows))
	}
	r := rows[0]
	if field := firstMissing(
		metadataField{"State", r.State == nil || strings.TrimSpace(*r.State) == ""},
		metadataField{"Repeat", r.Repeat == nil || strings.TrimSpace(*r.Repeat) == ""},
		metadataField{"Position", r.Position == nil}, metadataField{"Shuffle", r.Shuffle == nil},
		metadataField{"Playlist", r.Playlist == nil}, metadataField{"PlaylistID", r.PlaylistID == nil},
		metadataField{"Name", r.Name == nil}, metadataField{"Artist", r.Artist == nil},
		metadataField{"Album", r.Album == nil}, metadataField{"Duration", r.Duration == nil},
		metadataField{"TrackID", r.TrackID == nil},
	); field != "" {
		return NowPlaying{}, fmt.Errorf("incomplete Now Playing metadata: missing or blank %s", field)
	}
	return NowPlaying{
		PlayerState: strings.TrimSpace(*r.State), PlayerPositionS: *r.Position,
		ShuffleEnabled: *r.Shuffle, SongRepeat: strings.TrimSpace(*r.Repeat),
		PlaylistName: strings.TrimSpace(*r.Playlist), PlaylistID: strings.TrimSpace(*r.PlaylistID),
		Track: NowPlayingTrack{
			Name: strings.TrimSpace(*r.Name), Artist: strings.TrimSpace(*r.Artist), Album: strings.TrimSpace(*r.Album),
			DurationS: *r.Duration, PersistentID: strings.TrimSpace(*r.TrackID),
		},
	}, nil
}

const nowPlayingScript = `
use framework "Foundation"
use scripting additions

on checkMediaError(codeNumber)
 if codeNumber is not -1728 and codeNumber is not -1701 then error number codeNumber
end checkMediaError

on mediaFields()
 tell application "Music"
  set pl to missing value
  try
   set pl to current playlist
  on error number codeNumber
   my checkMediaError(codeNumber)
  end try
  set pName to ""
  set pID to ""
  if pl is not missing value then
   try
    set fieldValue to name of pl
    if fieldValue is not missing value then set pName to fieldValue as text
   on error number codeNumber
    my checkMediaError(codeNumber)
   end try
   try
    set fieldValue to persistent ID of pl
    if fieldValue is not missing value then set pID to fieldValue as text
   on error number codeNumber
    my checkMediaError(codeNumber)
   end try
  end if
  set tr to missing value
  try
   set tr to current track
  on error number codeNumber
   my checkMediaError(codeNumber)
  end try
  set tName to ""
  set tArtist to ""
  set tAlbum to ""
  set tDur to 0
  set tPID to ""
  if tr is not missing value then
   try
    set fieldValue to name of tr
    if fieldValue is not missing value then set tName to fieldValue as text
   on error number codeNumber
    my checkMediaError(codeNumber)
   end try
   try
    set fieldValue to artist of tr
    if fieldValue is not missing value then set tArtist to fieldValue as text
   on error number codeNumber
    my checkMediaError(codeNumber)
   end try
   try
    set fieldValue to album of tr
    if fieldValue is not missing value then set tAlbum to fieldValue as text
   on error number codeNumber
    my checkMediaError(codeNumber)
   end try
   try
    set fieldValue to duration of tr
    if fieldValue is not missing value then set tDur to fieldValue as real
   on error number codeNumber
    my checkMediaError(codeNumber)
   end try
   try
    set fieldValue to persistent ID of tr
    if fieldValue is not missing value then set tPID to fieldValue as text
   on error number codeNumber
    my checkMediaError(codeNumber)
   end try
  end if
 end tell
 return {pName,pID,tName,tArtist,tAlbum,tDur,tPID}
end mediaFields

repeat 2 times
 set earlier to mediaFields()
 tell application "Music"
  set sh to shuffle enabled
  set rep to (song repeat as text)
  set ps to (player state as text)
  set pos to player position
 end tell
 set later to mediaFields()
 considering case
  if earlier is equal to later then
   set fields to {ps,pos,sh,rep} & later
   set playbackRow to current application's NSDictionary's dictionaryWithObjects:fields forKeys:{"State","Position","Shuffle","Repeat","Playlist","PlaylistID","Name","Artist","Album","Duration","TrackID"}
   set jsonData to current application's NSJSONSerialization's dataWithJSONObject:{playbackRow} options:0 |error|:(missing value)
   if jsonData is missing value then error "Could not serialize player metadata"
   return (current application's NSString's alloc()'s initWithData:jsonData encoding:(current application's NSUTF8StringEncoding)) as text
  end if
 end considering
end repeat
error "Music playback changed during read"
`
