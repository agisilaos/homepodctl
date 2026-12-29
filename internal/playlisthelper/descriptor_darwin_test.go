package playlisthelper

import (
	"encoding/binary"
	"reflect"
	"testing"
	"unsafe"
)

// A reply with a configurable number of rows. The caller supplies any
// descriptor payload and failure behavior needed by the test.
func fixtureEvents(n int) *appleEvents {
	return &appleEvents{
		build:   func(uint32, uint32, uint32, string, int, int16, int32, *aeDesc, uintptr, string) int32 { return 0 },
		send:    func(*aeDesc, *aeDesc, int32, int) int32 { return 0 },
		dispose: func(*aeDesc) int16 { return 0 },
		param: func(_ *aeDesc, key, _ uint32, _ *aeDesc) int16 {
			if key == fourCC("errn") {
				return -1701
			}
			return 0
		},
		count: func(_ *aeDesc, out *int) int16 { *out = n; return 0 },
		nth:   func(*aeDesc, int, uint32, *uint32, *aeDesc) int16 { return 0 },
	}
}

func TestInvalidDescriptorDimensions(t *testing.T) {
	t.Run("negative list count", func(t *testing.T) {
		a := fixtureEvents(-1)
		if rows, code := readProperties(a, playlistProperties, a.playlist); code != -1700 || rows != nil {
			t.Fatal(rows, code)
		}
	})
	t.Run("negative byte size", func(t *testing.T) {
		a := fixtureEvents(1)
		a.size = func(*aeDesc) int { return -1 }
		if b, code := a.bytes(&aeDesc{}); code != -1700 || b != nil {
			t.Fatal(b, code)
		}
	})
}

func TestReadListOwnership(t *testing.T) {
	for _, fail := range []string{"none", "count", "nth", "decode"} {
		t.Run(fail, func(t *testing.T) {
			a := fixtureEvents(3)
			var released []uint32
			a.dispose = func(row *aeDesc) int16 {
				if row.kind != 0 {
					released = append(released, row.kind)
				}
				return 0
			}
			a.param = func(_ *aeDesc, key, kind uint32, out *aeDesc) int16 {
				if key == fourCC("errn") {
					return -1701
				}
				if key != fourCC("----") || kind != fourCC("list") {
					t.Fatalf("key=%x kind=%x", key, kind)
				}
				out.kind = 99
				return 0
			}
			if fail == "count" {
				a.count = func(*aeDesc, *int) int16 { return -1712 }
			}
			a.nth = func(list *aeDesc, index int, kind uint32, _ *uint32, row *aeDesc) int16 {
				if list.kind != 99 || kind != fourCC("****") {
					t.Fatal(list, kind)
				}
				if index == 2 && fail == "nth" {
					return -1712
				}
				row.kind = uint32(index)
				return 0
			}
			rows, status := readProperties(a, playlistProperties, func(row *aeDesc) (int, int16) {
				if row.kind == 2 && fail == "decode" {
					return 0, -1712
				}
				return int(row.kind), 0
			})
			want := map[string][]uint32{"none": {1, 2, 3, 99}, "count": {99}, "nth": {1, 99}, "decode": {1, 2, 99}}[fail]
			if !reflect.DeepEqual(released, want) {
				t.Fatalf("released %v, want %v", released, want)
			}
			if fail == "none" {
				if status != 0 || !reflect.DeepEqual(rows, []int{1, 2, 3}) {
					t.Fatal(rows, status)
				}
			} else if rows != nil || status != -1712 {
				t.Fatal(rows, status)
			}
		})
	}
}

// Fill descriptor bytes without loading CoreServices.
func fixtureBytes(a *appleEvents, data []byte) {
	a.size = func(*aeDesc) int { return len(data) }
	a.data = func(_ *aeDesc, first *byte, n int) int16 {
		copy(unsafe.Slice(first, n), data)
		return 0
	}
}

func TestReplyErrorNumber(t *testing.T) {
	a := fixtureEvents(1)
	code := int32(-1743)
	fixtureBytes(a, binary.NativeEndian.AppendUint32(nil, uint32(code)))
	a.param = func(_ *aeDesc, key, kind uint32, _ *aeDesc) int16 {
		if key != fourCC("errn") || kind != fourCC("long") {
			t.Fatal("attempted to read result after error")
		}
		return 0
	}
	if got := a.get(playlistProperties, "list", &aeDesc{}); got != code {
		t.Fatal(got)
	}
}
