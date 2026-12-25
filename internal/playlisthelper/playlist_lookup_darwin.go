package playlisthelper

import "unicode/utf8"

// The request parser admits only 16 hexadecimal digits. Ask Music for
// names matching the ID in one event, without enumerating other properties.
func (a *appleEvents) lookupPlaylist(id string) ([]string, int32) {
	query := `'----':obj {want:type(prop),form:enum(prop),seld:type(pnam),from:obj {want:type(cUsP),form:enum(test),seld:cmpd {relo:enum('=   '),obj1:obj {want:type(prop),form:enum(prop),seld:type(pPIS),from:exmn()},obj2:utf8("` + id + `")},from:null()}}`
	var rows aeDesc
	if e := a.get(query, "list", &rows); e != 0 {
		return nil, e
	}
	defer a.dispose(&rows)
	var count int
	if e := a.count(&rows, &count); e != 0 {
		return nil, int32(e)
	}
	if count == 0 {
		return nil, -1728
	}
	if count != 1 {
		return nil, -1700
	}
	var name aeDesc
	if e := a.nth(&rows, 1, fourCC("utf8"), nil, &name); e != 0 {
		return nil, int32(e)
	}
	defer a.dispose(&name)
	b, e := a.bytes(&name)
	if e != 0 {
		return nil, int32(e)
	}
	// Reject bad descriptor data before the JSON encoder replaces it.
	if !utf8.Valid(b) {
		return nil, -1700
	}
	return []string{string(b)}, 0
}
