// Package playlisthelper implements the CLI's private playlist and AirPlay reader process.
package playlisthelper

import (
	"os"
	"os/exec"
	"runtime"
)

const name = "homepodctl-playlist-reader"
const protocol = "--playlist-pipe-v2"

// Only hosts that dispatch the private protocol may re-execute themselves.
var enabled bool

// Enable opts the host in at startup, before it starts processing commands.
func Enable()       { enabled = runtime.GOOS == "darwin" }
func Enabled() bool { return enabled }

func IsChild() bool { return len(os.Args) == 2 && os.Args[0] == name && os.Args[1] == protocol }

func Command() (*exec.Cmd, error) {
	path, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(path, protocol)
	cmd.Args[0] = name
	return cmd, nil
}
