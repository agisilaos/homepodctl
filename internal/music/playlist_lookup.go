package music

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/agisilaos/homepodctl/internal/inputdiag"
)

func FindUserPlaylistNameByPersistentID(ctx context.Context, persistentID string) (string, error) {
	// Only fixed-width hex IDs may enter the helper protocol. Preserve the
	// original quoted Music lookup for all other inputs.
	var out string
	err := errUseScript
	if _, e := strconv.ParseUint(persistentID, 16, 64); len(persistentID) == 16 && e == nil {
		req := readRequest{operation: lookupPlaylist, playlistID: persistentID}
		_, err = runMusicRead(ctx, func(ctx context.Context) ([]byte, error) {
			return musicReader.read(ctx, req, func(raw []byte) error {
				var names []*string
				if e := decodeMetadata(raw, &names); e != nil {
					return e
				}
				if len(names) != 1 {
					return fmt.Errorf("expected one playlist name, got %d", len(names))
				}
				if names[0] == nil {
					return errors.New("expected one playlist name, got null")
				}
				out = *names[0]
				return nil
			})
		})
	}
	if errors.Is(err, errUseScript) {
		out, err = runAppleScript(ctx, fmt.Sprintf(`
tell application "Music"
 return name of (some user playlist whose persistent ID is %s)
end tell
`, quoteAppleScriptString(persistentID)))
	}
	if err != nil {
		return "", err
	}
	if err := inputdiag.UTF8([]byte(out)); err != nil {
		return "", fmt.Errorf("playlist reply: %w", err)
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "", fmt.Errorf("playlist not found for id: %q", persistentID)
	}
	return out, nil
}
