package main

import (
	"maps"
	"strings"
	"sync"
)

// Schemas describe output on the wire. Optional fields stay optional, and
// additional properties remain allowed for forward compatibility.
type shape = map[string]any

func objectSchema(required string, properties shape) shape {
	s := shape{"type": "object", "properties": properties}
	if required != "" {
		s["required"] = strings.Fields(required)
	}
	return s
}

func arraySchema(items shape) shape { return shape{"type": "array", "items": items} }

func nullableArray(items shape) shape {
	return shape{"type": []string{"array", "null"}, "items": items}
}

// The registry is read-only. Most invocations never need the schema trees.
var cliSchemas = sync.OnceValue(outputSchemas)

func outputSchemas() map[string]shape {
	text := shape{"type": "string"}
	boolean := shape{"type": "boolean"}
	integer := shape{"type": "integer"}
	number := shape{"type": "number"}
	names := arraySchema(text)
	device := objectSchema("name kind available selected active volume", shape{
		"name": text, "kind": text, "available": boolean, "selected": boolean, "active": boolean,
		"volume": integer, "networkAddress": text, "persistentID": text,
	})
	playlist := objectSchema("persistentID name smart genius", shape{
		"persistentID": text, "name": text, "smart": boolean, "genius": boolean,
	})
	doctor := objectSchema("ok checkedAt checks", shape{
		"ok": boolean, "checkedAt": text,
		"checks": arraySchema(objectSchema("name status message", shape{
			"name": text, "status": shape{"type": "string", "enum": []string{"pass", "warn", "fail"}}, "message": text, "tip": text,
		})),
	})
	nowPlaying := objectSchema("playerState playerPositionSeconds shuffleEnabled songRepeat track outputs", shape{
		"playerState": text, "playerPositionSeconds": number, "shuffleEnabled": boolean, "songRepeat": text,
		"playlistName": text, "playlistPersistentID": text, "outputs": nullableArray(device),
		"track": objectSchema("durationSeconds", shape{
			"name": text, "artist": text, "album": text, "durationSeconds": number, "persistentID": text,
		}),
	})
	step := objectSchema("index type input ok skipped durationMs", shape{
		"index": shape{"type": "integer", "description": "Zero-based position in the routine."},
		"type":  text, "ok": boolean, "skipped": boolean, "error": text, "durationMs": integer,
		"input": objectSchema("type", shape{
			"type": text, "rooms": names, "query": text, "playlistId": text, "value": integer, "state": text, "timeout": text, "action": text,
		}),
		"resolved": objectSchema("backend", shape{
			"backend": text, "rooms": names, "query": text, "playlistId": text, "volume": integer, "shuffle": boolean,
			"value": integer, "state": text, "timeout": text, "action": text,
		}),
	})
	schemas := map[string]shape{
		"devices":   arraySchema(device),
		"playlists": arraySchema(playlist),
		"aliases": arraySchema(objectSchema("name backend rooms target", shape{
			"name": text, "backend": text, "rooms": nullableArray(text), "target": text, "playlistId": text,
			"invalidPlaylistId": shape{"type": "boolean", "description": "A whitespace-only AirPlay pin prevents execution even if a playlist query is present."},
		})),
		"status-result": objectSchema("ok player connection", shape{
			"ok": boolean, "player": text, "route": names, "volume": integer,
			"track": objectSchema("", shape{"name": text, "artist": text, "album": text}),
			"outputs": arraySchema(objectSchema("deviceName room volume", shape{
				"deviceName": text, "room": text, "volume": integer, "kind": text,
			})),
			"connection": objectSchema("music automation", shape{"music": text, "automation": text, "message": text}),
		}),
		"doctor-report":     doctor,
		"config-validation": objectSchema("ok path", shape{"ok": boolean, "path": text, "errors": names}),
		"config-value": objectSchema("path value", shape{
			"path": text, "value": shape{"type": []string{"string", "integer", "boolean", "array", "null"}, "items": text},
		}),
		"setup-result": objectSchema("ok configPath configUpdated defaults doctor next", shape{
			"ok": boolean, "configPath": text, "configUpdated": boolean, "doctor": doctor,
			"devices": arraySchema(device), "deviceError": text, "playlists": arraySchema(playlist), "playlistError": text,
			"warnings": names, "next": nullableArray(text),
			"defaults": objectSchema("backend rooms shuffle volume", shape{
				"backend": text, "rooms": nullableArray(text), "playlistId": text, "shuffle": boolean, "volume": shape{"type": []string{"integer", "null"}},
			}),
			"discovery": objectSchema("rooms playlist", shape{
				"rooms":    arraySchema(objectSchema("name state previouslySaved", shape{"name": text, "state": text, "previouslySaved": boolean})),
				"playlist": objectSchema("state", shape{"state": text, "name": text}),
			}),
		}),
		"automation-init": objectSchema("preset name content", shape{
			"preset": text, "name": text, "content": shape{"type": "string", "description": "Generated YAML routine."},
		}),
		"automation-result": objectSchema("name version mode ok steps", shape{
			"name": text, "version": text, "mode": text, "ok": boolean, "startedAt": text, "endedAt": text, "durationMs": integer, "steps": arraySchema(step),
		}),
		"action-result": objectSchema("ok action", shape{
			"ok":     shape{"type": "boolean", "description": "When dryRun is true, success means the preview completed without requesting playback. Otherwise, for direct AirPlay play, success means Music accepted the request."},
			"action": text, "dryRun": boolean, "backend": text, "rooms": names, "playlist": text, "playlistId": text, "shortcut": text,
			"volume": shape{"type": "integer", "minimum": 0, "maximum": 100}, "shuffle": boolean, "nowPlaying": nowPlaying,
			"confirmation": shape{
				"type": "string", "enum": []string{"confirmed", "unconfirmed"},
				"description": "Direct AirPlay play checks the playing playlist and any resolved rooms. Confirmation cannot establish audibility.",
			},
			"confirmationReason": text,
		}),
		"error-response": objectSchema("ok error", shape{
			"ok": shape{"const": false},
			"error": objectSchema("code message exitCode", shape{
				"code": text, "message": text, "exitCode": shape{"type": "integer", "description": "Process exit status for this error on stderr."},
			}),
		}),
		"plan-response": objectSchema("ok command args plan", shape{
			"ok": shape{"const": true}, "command": text, "args": names, "plan": shape{"type": "object"},
		}),
	}
	for name, schema := range schemas {
		// Reused nested shapes must not inherit the root dialect declaration.
		schemas[name] = maps.Clone(schema)
		schemas[name]["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	}
	return schemas
}
