package playlisthelper

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"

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
	api, err := loadAppleEvents()
	if err != nil {
		return serveRequests(os.Stdin, os.Stdout, nil)
	}
	return serveRequests(os.Stdin, os.Stdout, api.read)
}

func (a *appleEvents) read(req helperRequest) (any, int32) {
	switch req.operation {
	case lookupName:
		return a.lookupPlaylist(req.playlistID)
	case nowPlaying:
		return readPlayer(a.media, a.controls)
	case listDevices:
		return readProperties(a, deviceProperties, a.device)
	case listPlaylists:
		return readProperties(a, playlistProperties, a.playlist)
	default:
		return nil, -1700
	}
}

func serveRequests(in io.Reader, out io.Writer, read func(helperRequest) (any, int32)) int {
	requests := bufio.NewScanner(in)
	replies := bufio.NewWriter(out)
	enc := json.NewEncoder(replies)
	for requests.Scan() {
		id := requests.Text()
		req, ok := parseRequest(id)
		if !ok {
			return 1
		}
		if _, err := fmt.Fprintf(replies, "%s ", id); err != nil {
			return 1
		}
		// A nil reader means CoreServices was unavailable at startup.
		var err error
		if read == nil {
			_, err = fmt.Fprintln(replies, "!unsupported")
		} else {
			rows, status := read(req)
			switch {
			case req.operation == nowPlaying && status == playerChanged:
				_, err = fmt.Fprintln(replies, "!changed")
			case status != 0:
				_, err = fmt.Fprintf(replies, "!%d\n", status)
			default:
				err = enc.Encode(rows)
			}
		}
		// The parent waits for a complete line before sending its next request.
		if err != nil || replies.Flush() != nil {
			return 1
		}
	}
	if requests.Err() != nil {
		return 1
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
	if n < 0 {
		return nil, -1700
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
	return decodePlaylist(func(key, kind string) ([]byte, int16) { return a.field(row, key, kind) })
}

type propertyReader func(string, string) ([]byte, int16)

func textProperty(field propertyReader, key string) (string, int16) {
	return descriptorText(field(key, "utf8"))
}

// Reject malformed descriptor data before the JSON encoder replaces bytes.
func descriptorText(b []byte, code int16) (string, int16) {
	if code != 0 {
		return "", code
	}
	if !utf8.Valid(b) {
		return "", -1700
	}
	return string(b), 0
}

func boolProperty(field propertyReader, key string) (bool, int16) {
	b, e := field(key, "bool")
	if e != 0 {
		return false, e
	}
	if len(b) != 1 {
		return false, -1700
	}
	return b[0] != 0, 0
}

func decodePlaylist(field propertyReader) (playlist, int16) {
	id, e := textProperty(field, "pPIS")
	if e != 0 {
		return playlist{}, e
	}
	name, e := textProperty(field, "pnam")
	if e != 0 {
		return playlist{}, e
	}
	smart, e := boolProperty(field, "pSmt")
	if e != 0 {
		return playlist{}, e
	}
	genius, e := boolProperty(field, "pGns")
	if e != 0 {
		return playlist{}, e
	}
	return playlist{PersistentID: id, Name: name, Smart: smart, Genius: genius}, 0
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
	size := a.size(d)
	if size < 0 {
		return nil, -1700
	}
	b := make([]byte, size)
	if len(b) == 0 {
		return b, 0
	}
	return b, a.data(d, &b[0], len(b))
}
