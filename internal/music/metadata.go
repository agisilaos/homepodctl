package music

import (
	"encoding/json"

	"github.com/agisilaos/homepodctl/internal/inputdiag"
)

// encoding/json replaces invalid UTF-8. Never turn corrupted text into a
// different, apparently valid playlist name or playback destination.
func decodeMetadata(raw []byte, target any) error {
	if err := inputdiag.UTF8(raw); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return inputdiag.JSON(raw, 0, err)
	}
	return nil
}

// Report a stable field name without including any library values.
type metadataField struct {
	name    string
	missing bool
}

func firstMissing(fields ...metadataField) string {
	for _, field := range fields {
		if field.missing {
			return field.name
		}
	}
	return ""
}
