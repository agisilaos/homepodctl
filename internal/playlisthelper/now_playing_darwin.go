package playlisthelper

import (
	"encoding/binary"
	"math"
)

// Private status for a second transition during the bounded retry.
const playerChanged int32 = 1

type mediaInfo struct {
	Playlist, PlaylistID         string
	Name, Artist, Album, TrackID string
	Duration                     float64
}

type playerControls struct {
	State, Repeat string
	Shuffle       bool
	Position      float64
}

type playerRow struct {
	mediaInfo
	playerControls
}

// Music has no single request for both the player and its current objects.
// Bracket the controls with fresh metadata, including names for streams
// without IDs. Retry once if those observations disagree.
func readPlayer(media func() (mediaInfo, int32), controls func() (playerControls, int32)) ([]playerRow, int32) {
	for attempt := 0; attempt < 2; attempt++ {
		before, e := media()
		if e != 0 {
			return nil, e
		}
		state, e := controls()
		if e != 0 {
			return nil, e
		}
		after, e := media()
		if e != 0 {
			return nil, e
		}
		if before == after {
			return []playerRow{{after, state}}, 0
		}
	}
	return nil, playerChanged
}

func (a *appleEvents) media() (mediaInfo, int32) {
	var v mediaInfo
	for _, key := range []string{"pTrk", "pPla"} {
		query := "'----':obj {want:type(prop),form:enum(prop),seld:type(pALL),from:obj {want:type(prop),form:enum(prop),seld:type(" + key + "),from:null()}}"
		var row aeDesc
		code := a.get(query, "reco", &row)
		if code == -1728 { // No current track or playlist.
			continue
		}
		if code != 0 {
			return mediaInfo{}, code
		}
		defer a.dispose(&row)
		field := func(key, kind string) ([]byte, int16) { return a.field(&row, key, kind) }
		if key == "pTrk" {
			if e := decodeTrack(&v, field); e != 0 {
				return mediaInfo{}, int32(e)
			}
		} else {
			if e := optionalText(field, "pnam", &v.Playlist); e != 0 {
				return mediaInfo{}, int32(e)
			}
			if e := optionalText(field, "pPIS", &v.PlaylistID); e != 0 {
				return mediaInfo{}, int32(e)
			}
		}
	}
	return v, 0
}

func optionalText(field propertyReader, key string, dst *string) int16 {
	value, e := textProperty(field, key)
	if e == -1701 {
		return 0
	}
	if e != 0 {
		return e
	}
	*dst = value
	return 0
}

func decodeTrack(v *mediaInfo, field propertyReader) int16 {
	for _, item := range []struct {
		key string
		dst *string
	}{
		{"pnam", &v.Name}, {"pArt", &v.Artist}, {"pAlb", &v.Album}, {"pPIS", &v.TrackID},
	} {
		if e := optionalText(field, item.key, item.dst); e != 0 {
			return e
		}
	}
	b, e := field("pDur", "sing")
	if e == -1701 {
		return 0
	}
	if e != 0 {
		return e
	}
	if len(b) != 4 {
		return -1700
	}
	var valid bool
	v.Duration, valid = playerSeconds(binary.NativeEndian.Uint32(b))
	if !valid {
		return -1700
	}
	return 0
}

var states = map[uint32]string{
	fourCC("kPSS"): "stopped", fourCC("kPSP"): "playing", fourCC("kPSp"): "paused",
	fourCC("kPSF"): "fast forwarding", fourCC("kPSR"): "rewinding",
}
var repeats = map[uint32]string{fourCC("kRpO"): "off", fourCC("kRp1"): "one", fourCC("kAll"): "all"}

// Read just the four player properties. Application-wide pALL also
// enumerates unrelated properties, including AirPlay references.
func (a *appleEvents) scalar(key, kind string) (uint32, int32) {
	query := "'----':obj {want:type(prop),form:enum(prop),seld:type(" + key + "),from:null()}"
	var d aeDesc
	if e := a.get(query, kind, &d); e != 0 {
		return 0, e
	}
	defer a.dispose(&d)
	b, e := a.bytes(&d)
	if e != 0 {
		return 0, int32(e)
	}
	if kind == "bool" && len(b) == 1 {
		return uint32(b[0]), 0
	}
	if len(b) != 4 || kind == "bool" {
		return 0, -1700
	}
	return binary.NativeEndian.Uint32(b), 0
}

func (a *appleEvents) controls() (playerControls, int32) {
	return decodeControls(a.scalar)
}

func playerSeconds(bits uint32) (float64, bool) {
	value := float64(math.Float32frombits(bits))
	return value, !math.IsNaN(value) && !math.IsInf(value, 0)
}

func decodeControls(read func(string, string) (uint32, int32)) (playerControls, int32) {
	var v playerControls
	repeat, e := read("pRpt", "enum")
	if e != 0 {
		return v, e
	}
	shuffle, e := read("pShE", "bool")
	if e != 0 {
		return v, e
	}
	state, e := read("pPlS", "enum")
	if e != 0 {
		return v, e
	}
	pos, e := read("pPos", "sing")
	if e != 0 {
		return v, e
	}
	v.State = states[state]
	v.Repeat = repeats[repeat]
	v.Shuffle = shuffle != 0
	var valid bool
	v.Position, valid = playerSeconds(pos)
	if v.State == "" || v.Repeat == "" || !valid {
		return v, -1700
	}
	return v, 0
}
