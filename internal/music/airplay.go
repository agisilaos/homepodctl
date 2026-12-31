package music

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
)

func ListAirPlayDevices(ctx context.Context) ([]AirPlayDevice, error) {
	var devices []AirPlayDevice
	_, err := runMusicRead(ctx, func(ctx context.Context) ([]byte, error) {
		return musicReader.read(ctx, readRequest{operation: readDevices}, func(payload []byte) error {
			var err error
			devices, err = decodeDevices(payload)
			return err
		})
	})
	if errors.Is(err, errUseScript) {
		return listDevicesByScript(ctx)
	}
	if err != nil {
		return nil, err
	}
	return devices, nil
}

func decodeDevices(out []byte) ([]AirPlayDevice, error) {
	// Missing fields must never appear as an unselected or inactive output.
	var rows []struct {
		Name, Kind, NetworkAddress, PersistentID *string
		Available, Selected, Active              *bool
		Volume                                   *int
	}
	if err := decodeMetadata(out, &rows); err != nil {
		return nil, fmt.Errorf("decode device metadata: %w", err)
	}
	if rows == nil {
		return nil, errors.New("device metadata must be an array")
	}
	if len(rows) == 0 {
		return nil, nil
	}
	devices := make([]AirPlayDevice, 0, len(rows))
	for i, r := range rows {
		if field := firstMissing(
			metadataField{"name", r.Name == nil}, metadataField{"kind", r.Kind == nil},
			metadataField{"available", r.Available == nil}, metadataField{"selected", r.Selected == nil},
			metadataField{"active", r.Active == nil}, metadataField{"volume", r.Volume == nil},
			metadataField{"networkAddress", r.NetworkAddress == nil}, metadataField{"persistentID", r.PersistentID == nil},
		); field != "" {
			return nil, fmt.Errorf("incomplete device metadata record %d: missing %s", i+1, field)
		}
		devices = append(devices, AirPlayDevice{
			Name: strings.TrimSpace(*r.Name), Kind: strings.TrimSpace(*r.Kind),
			Available: *r.Available, Selected: *r.Selected, Active: *r.Active, Volume: *r.Volume,
			NetworkAddress: strings.TrimSpace(*r.NetworkAddress), PersistentID: strings.TrimSpace(*r.PersistentID),
		})
	}
	return devices, nil
}

const deviceScript = `
use framework "Foundation"
use scripting additions

on deviceRecord(valuesList)
 return current application's NSDictionary's dictionaryWithObjects:valuesList forKeys:{"name", "kind", "available", "selected", "active", "volume", "networkAddress", "persistentID"}
end deviceRecord

set deviceRecords to current application's NSMutableArray's array()
tell application "Music"
 repeat with d in (every AirPlay device)
  set rowValues to {name of d, kind of d as text, available of d, selected of d, active of d, sound volume of d, network address of d as text, persistent ID of d as text}
  set deviceRow to my deviceRecord(rowValues)
  deviceRecords's addObject:deviceRow
 end repeat
end tell
set jsonData to current application's NSJSONSerialization's dataWithJSONObject:deviceRecords options:0 |error|:(missing value)
if jsonData is missing value then error "Could not serialize device metadata"
return (current application's NSString's alloc()'s initWithData:jsonData encoding:(current application's NSUTF8StringEncoding)) as text
`

func listDevicesByScript(ctx context.Context) ([]AirPlayDevice, error) {
	raw, err := runMusicRead(ctx, func(ctx context.Context) ([]byte, error) { return readScript(ctx, deviceScript) })
	if err != nil {
		return nil, err
	}
	// Custom osascript runners may signal a successful empty discovery with no output.
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	devices, err := decodeDevices(raw)
	if err != nil {
		return nil, &ScriptError{Err: err}
	}
	return devices, nil
}
