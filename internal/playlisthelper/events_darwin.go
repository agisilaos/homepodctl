package playlisthelper

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/ebitengine/purego"
)

// playlist is the wire representation decoded and validated by music.
type playlist struct {
	PersistentID string `json:"persistentID"`
	Name         string `json:"name"`
	Smart        bool   `json:"smart"`
	Genius       bool   `json:"genius"`
}

type helperOperation byte

const (
	listPlaylists helperOperation = 0
	listDevices   helperOperation = 'D'
	nowPlaying    helperOperation = 'N'
	lookupName    helperOperation = 'Q'
)

type helperRequest struct {
	operation  helperOperation
	playlistID string
}

// Lookup frames are Q<hex playlist ID>:<sequence>. Other reads carry only a
// sequence with an optional device or Now Playing prefix.
func parseRequest(id string) (helperRequest, bool) {
	if id == "" {
		return helperRequest{}, false
	}
	req := helperRequest{operation: listPlaylists}
	number := id
	switch op := helperOperation(id[0]); op {
	case listDevices, nowPlaying:
		req.operation = op
		number = id[1:]
	case lookupName:
		target, seq, ok := strings.Cut(id[1:], ":")
		if !ok || len(target) != 16 {
			return helperRequest{}, false
		}
		if _, err := strconv.ParseUint(target, 16, 64); err != nil {
			return helperRequest{}, false
		}
		req = helperRequest{operation: op, playlistID: target}
		number = seq
	}
	if _, err := strconv.ParseUint(number, 10, 64); err != nil {
		return helperRequest{}, false
	}
	return req, true
}

// Serve handles private requests until the parent closes stdin.
func Serve() int {
	runtime.LockOSThread()
	api, loadErr := loadAppleEvents()
	requests := bufio.NewScanner(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	for requests.Scan() {
		id := requests.Text()
		req, ok := parseRequest(id)
		if !ok {
			return 1
		}
		if _, err := fmt.Fprintf(os.Stdout, "%s ", id); err != nil {
			return 1
		}
		if loadErr != nil {
			if _, err := fmt.Fprintln(os.Stdout, "!unsupported"); err != nil {
				return 1
			}
			continue
		}
		var rows any
		var status int32
		switch req.operation {
		case lookupName:
			rows, status = api.lookupPlaylist(req.playlistID)
		case nowPlaying:
			rows, status = readPlayer(api.media, api.controls)
		case listDevices:
			rows, status = readProperties(api, deviceProperties, api.device)
		case listPlaylists:
			rows, status = readProperties(api, playlistProperties, api.playlist)
		}
		if req.operation == nowPlaying && status == playerChanged {
			if _, err := fmt.Fprintln(os.Stdout, "!changed"); err != nil {
				return 1
			}
			continue
		}
		if status != 0 {
			if _, err := fmt.Fprintf(os.Stdout, "!%d\n", status); err != nil {
				return 1
			}
			continue
		}
		if err := enc.Encode(rows); err != nil {
			return 1
		}
	}
	return 0
}

// AEDataModel.h packs AEDesc on two-byte boundaries on both Darwin targets.
// Its handle is opaque and must be released by AEDisposeDesc.
type aeDesc struct {
	kind   uint32
	handle [8]byte
}

// CoreServices uses 32-bit OSStatus for build/send and 16-bit OSErr for descriptor calls.
type appleEvents struct {
	build   func(uint32, uint32, uint32, string, int, int16, int32, *aeDesc, uintptr, string) int32
	send    func(*aeDesc, *aeDesc, int32, int) int32
	dispose func(*aeDesc) int16
	param   func(*aeDesc, uint32, uint32, *aeDesc) int16
	count   func(*aeDesc, *int) int16
	nth     func(*aeDesc, int, uint32, *uint32, *aeDesc) int16
	size    func(*aeDesc) int
	data    func(*aeDesc, *byte, int) int16
}

func loadAppleEvents() (*appleEvents, error) {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/CoreServices", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil, err
	}
	var a appleEvents
	for symbol, fn := range map[string]any{
		"AEBuildAppleEvent": &a.build, "AESendMessage": &a.send, "AEDisposeDesc": &a.dispose,
		"AEGetParamDesc": &a.param, "AECountItems": &a.count, "AEGetNthDesc": &a.nth,
		"AEGetDescDataSize": &a.size, "AEGetDescData": &a.data,
	} {
		addr, err := purego.Dlsym(lib, symbol)
		if err != nil {
			return nil, err
		}
		purego.RegisterFunc(fn, addr)
	}
	return &a, nil
}

func fourCC(code string) uint32 { return binary.BigEndian.Uint32([]byte(code)) }

// Music.sdef: properties of every user playlist. A single event keeps each
// name and its flags together with the ID even during library changes.
const playlistProperties = "'----':obj {want:type(prop),form:enum(prop),seld:type(pALL),from:obj {want:type(cUsP),form:enum(indx),seld:abso('all '),from:null()}}"
const deviceProperties = "'----':obj {want:type(prop),form:enum(prop),seld:type(pALL),from:obj {want:type(cAPD),form:enum(indx),seld:abso('all '),from:null()}}"

func (a *appleEvents) get(query, kind string, result *aeDesc) int32 {
	const music = "com.apple.Music"
	var event, reply aeDesc
	if e := a.build(fourCC("core"), fourCC("getd"), fourCC("bund"), music, len(music), -1, 0, &event, 0, query); e != 0 {
		return int32(e)
	}
	defer a.dispose(&event)
	const waitReplyCanInteract = 0x03 | 0x20
	if e := a.send(&event, &reply, waitReplyCanInteract, 30*60); e != 0 {
		return int32(e)
	}
	defer a.dispose(&reply)
	if b, e := a.field(&reply, "errn", "long"); e == 0 && len(b) == 4 {
		if code := int32(binary.NativeEndian.Uint32(b)); code != 0 {
			return code
		}
	}
	return int32(a.param(&reply, fourCC("----"), fourCC(kind), result))
}

func readProperties[T any](a *appleEvents, query string, decode func(*aeDesc) (T, int16)) ([]T, int32) {
	var rows aeDesc
	if e := a.get(query, "list", &rows); e != 0 {
		return nil, e
	}
	defer a.dispose(&rows)
	var n int
	if e := a.count(&rows, &n); e != 0 {
		return nil, int32(e)
	}
	result := make([]T, n)
	for i := range result {
		row, e := readRow(a, &rows, i+1, decode)
		if e != 0 {
			return nil, int32(e)
		}
		result[i] = row
	}
	return result, 0
}

func readRow[T any](a *appleEvents, rows *aeDesc, index int, decode func(*aeDesc) (T, int16)) (T, int16) {
	var row aeDesc
	if e := a.nth(rows, index, fourCC("****"), nil, &row); e != 0 {
		var zero T
		return zero, e
	}
	defer a.dispose(&row)
	return decode(&row)
}

func (a *appleEvents) playlist(row *aeDesc) (playlist, int16) {
	id, e := a.field(row, "pPIS", "utf8")
	if e != 0 {
		return playlist{}, e
	}
	name, e := a.field(row, "pnam", "utf8")
	if e != 0 {
		return playlist{}, e
	}
	smart, e := a.field(row, "pSmt", "bool")
	if e != 0 {
		return playlist{}, e
	}
	genius, e := a.field(row, "pGns", "bool")
	if e != 0 {
		return playlist{}, e
	}
	if len(smart) != 1 || len(genius) != 1 {
		return playlist{}, -1700
	}
	return playlist{PersistentID: string(id), Name: string(name), Smart: smart[0] != 0, Genius: genius[0] != 0}, 0
}

func (a *appleEvents) field(row *aeDesc, key, kind string) ([]byte, int16) {
	var d aeDesc
	if e := a.param(row, fourCC(key), fourCC(kind), &d); e != 0 {
		return nil, e
	}
	defer a.dispose(&d)
	return a.bytes(&d)
}

func (a *appleEvents) bytes(d *aeDesc) ([]byte, int16) {
	b := make([]byte, a.size(d))
	if len(b) == 0 {
		return b, 0
	}
	return b, a.data(d, &b[0], len(b))
}
