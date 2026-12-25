package playlisthelper

import "encoding/binary"

// Music.sdef's eAPD enumeration, as rendered by AppleScript.
var deviceKinds = map[uint32]string{
	fourCC("kAPC"): "computer", fourCC("kAPX"): "AirPort Express",
	fourCC("kAPT"): "Apple TV", fourCC("kAPO"): "AirPlay device",
	fourCC("kAPB"): "Bluetooth device", fourCC("kAPH"): "HomePod",
	fourCC("kAPV"): "TV", fourCC("kAPU"): "unknown",
}

type device struct {
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	Available      bool   `json:"available"`
	Selected       bool   `json:"selected"`
	Active         bool   `json:"active"`
	Volume         int    `json:"volume"`
	NetworkAddress string `json:"networkAddress"`
	PersistentID   string `json:"persistentID"`
}

func (a *appleEvents) device(row *aeDesc) (device, int16) {
	return decodeDevice(func(key, kind string) ([]byte, int16) { return a.field(row, key, kind) })
}

func decodeDevice(field func(string, string) ([]byte, int16)) (device, int16) {
	var d device
	kind, e := field("pKnd", "enum")
	if e != 0 {
		return d, e
	}
	if len(kind) != 4 {
		return d, -1700
	}
	d.Kind = deviceKinds[binary.NativeEndian.Uint32(kind)]
	if d.Kind == "" {
		return d, -1700
	}
	name, e := field("pnam", "utf8")
	if e != 0 {
		return d, e
	}
	d.Name = string(name)
	id, e := field("pPIS", "utf8")
	if e != 0 {
		return d, e
	}
	d.PersistentID = string(id)
	address, e := field("pMAC", "utf8")
	// Music omits the local computer's address from pALL. Preserve the
	// text returned by the existing "network address ... as text" script.
	if e == -1701 && d.Kind == "computer" {
		d.NetworkAddress = "missing value"
	} else if e != 0 {
		return d, e
	} else {
		d.NetworkAddress = string(address)
	}
	volume, e := field("pVol", "long")
	if e != 0 {
		return d, e
	}
	if len(volume) != 4 {
		return d, -1700
	}
	d.Volume = int(int32(binary.NativeEndian.Uint32(volume)))
	for _, flag := range []struct {
		key string
		dst *bool
	}{{"pAva", &d.Available}, {"selc", &d.Selected}, {"pAct", &d.Active}} {
		b, e := field(flag.key, "bool")
		if e != 0 {
			return d, e
		}
		if len(b) != 1 {
			return d, -1700
		}
		*flag.dst = b[0] != 0
	}
	return d, 0
}
