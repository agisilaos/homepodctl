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

func decodeDevice(field propertyReader) (device, int16) {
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
	name, e := textProperty(field, "pnam")
	if e != 0 {
		return d, e
	}
	d.Name = name
	id, e := textProperty(field, "pPIS")
	if e != 0 {
		return d, e
	}
	d.PersistentID = id
	address, e := textProperty(field, "pMAC")
	// Music omits the local computer's address from pALL. Preserve the
	// text returned by the existing "network address ... as text" script.
	if e == -1701 && d.Kind == "computer" {
		d.NetworkAddress = "missing value"
	} else if e != 0 {
		return d, e
	} else {
		d.NetworkAddress = address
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
		value, e := boolProperty(field, flag.key)
		if e != 0 {
			return d, e
		}
		*flag.dst = value
	}
	return d, 0
}
