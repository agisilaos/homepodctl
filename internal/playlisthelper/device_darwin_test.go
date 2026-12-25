package playlisthelper

import (
	"encoding/binary"
	"testing"
)

func TestDeviceProperties(t *testing.T) {
	for _, tc := range []struct {
		missing, kind string
		ok            bool
	}{
		{"pMAC", "kAPC", true}, {"pMAC", "kAPH", false}, {"pAct", "kAPH", false}, {"pPIS", "kAPH", false}, {"", "kAPH", true}, {"", "xxxx", false},
	} {
		d, e := decodeDevice(func(key, kind string) ([]byte, int16) {
			if key == tc.missing {
				return nil, -1701
			}
			switch kind {
			case "enum":
				return binary.NativeEndian.AppendUint32(nil, fourCC(tc.kind)), 0
			case "long":
				return binary.NativeEndian.AppendUint32(nil, 55), 0
			case "bool":
				return []byte{1}, 0
			default:
				return []byte(key), 0
			}
		})
		if (e == 0) != tc.ok {
			t.Fatalf("%+v: %v", tc, e)
		}
		if tc.ok && tc.kind == "kAPC" && (d.NetworkAddress != "missing value" || d.Kind != "computer") {
			t.Fatal(d)
		}
		if tc.ok && tc.kind == "kAPH" && (d.Kind != "HomePod" || d.NetworkAddress != "pMAC" || d.Volume != 55 || !d.Active || !d.Available || !d.Selected || d.Name != "pnam" || d.PersistentID != "pPIS") {
			t.Fatal(d)
		}
	}
}

func TestDeviceRoutingFlags(t *testing.T) {
	for _, tc := range []struct {
		available, selected, active bool
	}{{true, true, false}, {true, false, false}, {false, false, false}, {true, true, true}} {
		flags := map[string]bool{"pAva": tc.available, "selc": tc.selected, "pAct": tc.active}
		d, err := decodeDevice(func(key, kind string) ([]byte, int16) {
			switch kind {
			case "enum":
				return binary.NativeEndian.AppendUint32(nil, fourCC("kAPH")), 0
			case "long":
				return binary.NativeEndian.AppendUint32(nil, 30), 0
			case "bool":
				value, ok := flags[key]
				if !ok {
					t.Fatalf("unexpected flag %s", key)
				}
				if value {
					return []byte{1}, 0
				}
				return []byte{0}, 0
			default:
				return []byte(key), 0
			}
		})
		if err != 0 || d.Available != tc.available || d.Selected != tc.selected || d.Active != tc.active {
			t.Fatalf("wanted %+v, got %+v (error %d)", tc, d, err)
		}
	}
}
