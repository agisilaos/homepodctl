package music

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/agisilaos/homepodctl/internal/playlisthelper"
)

type nativeReadError struct {
	operation string
	cause     error
}

func (e nativeReadError) Error() string { return e.cause.Error() }
func (e nativeReadError) Unwrap() error { return e.cause }

var errUseScript = errors.New("use AppleScript reader")

func readScript(ctx context.Context, script string) ([]byte, error) {
	out, err := runAppleScriptExec(ctx, script)
	if err != nil && ctx.Err() != nil {
		// CommandContext can report only the signal that killed osascript.
		err = errors.Join(ctx.Err(), err)
	}
	return out, err
}

var playlistExec = func(ctx context.Context) ([]byte, error) {
	out, err := musicReader.read(ctx, readRequest{operation: readPlaylists}, nil)
	if errors.Is(err, errUseScript) {
		return readScript(ctx, playlistScript)
	}
	return out, err
}

var musicReader = newMusicReader(func() (*exec.Cmd, error) {
	// Respect a custom osascript runner when one is configured on PATH.
	if path, _ := exec.LookPath("osascript"); !playlisthelper.Enabled() || (path != "" && path != "/usr/bin/osascript") {
		return nil, errUseScript
	}
	return playlisthelper.Command()
})

// The process owns the Apple Event connection, never a library snapshot.
// Exclusive access keeps each request paired with its own response.
type musicProcess struct {
	command  func() (*exec.Cmd, error)
	gate     chan struct{}
	cmd      *exec.Cmd
	input    io.WriteCloser
	output   *bufio.Reader
	pipe     *os.File
	done     chan struct{}
	sequence uint64
}

func newMusicReader(command func() (*exec.Cmd, error)) *musicProcess {
	return &musicProcess{command: command, gate: make(chan struct{}, 1)}
}

func (p *musicProcess) start() error {
	cmd, err := p.command()
	if err != nil {
		return err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	// Own the read end ourselves. Cmd.Wait closes StdoutPipe and could
	// otherwise discard the last complete reply when the child exits.
	out, writer, err := os.Pipe()
	if err != nil {
		in.Close()
		return err
	}
	cmd.Stdout = writer
	defer writer.Close()
	if err = cmd.Start(); err != nil {
		out.Close()
		return err
	}
	done := make(chan struct{})
	p.cmd, p.input, p.output = cmd, in, bufio.NewReader(out)
	p.pipe, p.done = out, done
	go func() {
		// One waiter per child. Notify stop before acquiring the request gate.
		_ = cmd.Wait()
		close(done)
		p.gate <- struct{}{}
		if p.cmd == cmd {
			p.clear()
		}
		<-p.gate
	}()
	return nil
}

// clear and stop require exclusive access (or an idle test fixture).
func (p *musicProcess) clear() {
	p.pipe.Close()
	p.cmd, p.input, p.output, p.pipe, p.done = nil, nil, nil, nil, nil
}

func (p *musicProcess) stop() {
	if p.cmd == nil {
		return
	}
	p.input.Close()
	p.cmd.Process.Kill()
	<-p.done
	p.clear()
}

func (p *musicProcess) shutdown() {
	p.gate <- struct{}{}
	p.stop()
	<-p.gate
}

// Playlist requests retain their numeric IDs. Echo the operation prefix
// with replies so different record formats cannot be interchanged.
type readOperation string

const (
	readPlaylists  readOperation = ""
	readDevices    readOperation = "D"
	readPlayer     readOperation = "N"
	lookupPlaylist readOperation = "Q"
)

type readRequest struct {
	operation  readOperation
	playlistID string
}

func (r readRequest) frame(sequence uint64) string {
	prefix := string(r.operation)
	if r.operation == lookupPlaylist {
		prefix += r.playlistID + ":"
	}
	return prefix + strconv.FormatUint(sequence, 10)
}

func (p *musicProcess) exchange(ctx context.Context, req readRequest) ([]byte, error) {
	if p.cmd == nil {
		if err := p.start(); err != nil {
			return nil, err
		}
	}
	// Kill only the process serving this request. A partial reply must never
	// become the next caller's response.
	proc := p.cmd.Process
	stop := context.AfterFunc(ctx, func() { proc.Kill() })
	defer stop()
	p.sequence++
	id := req.frame(p.sequence)
	if _, err := io.WriteString(p.input, id+"\n"); err != nil {
		return nil, err
	}
	line, err := p.output.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	replyID, line, ok := bytes.Cut(line, []byte(" "))
	if !ok || string(replyID) != id || len(line) == 0 {
		return nil, errors.New("mismatched Music helper reply")
	}
	if line[0] == '!' || (line[0] == '[' && json.Valid(line)) {
		return line, nil
	}
	return nil, errors.New("invalid Music helper reply")
}

func (op readOperation) name() string {
	if op == readPlayer {
		return "Now Playing"
	}
	if op == readDevices {
		return "device"
	}
	return "playlist"
}

func (p *musicProcess) read(ctx context.Context, req readRequest, validate func([]byte) error) ([]byte, error) {
	out, err := p.request(ctx, req, validate)
	if err != nil && !errors.Is(err, errUseScript) {
		return out, nativeReadError{req.operation.name(), err}
	}
	return out, err
}

func (p *musicProcess) request(ctx context.Context, req readRequest, validate func([]byte) error) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case p.gate <- struct{}{}:
	}
	defer func() { <-p.gate }()
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line, err := p.exchange(ctx, req)
		// Validate the payload while we still own the child. A malformed record
		// gets the same bounded recovery as a truncated or mismatched frame.
		if err == nil && line[0] != '!' && validate != nil {
			err = validate(line)
		}
		if ctx.Err() != nil {
			p.stop()
			return nil, ctx.Err()
		}
		if err != nil {
			p.stop()
			if errors.Is(err, errUseScript) {
				return nil, err
			}
			if attempt == 0 {
				continue
			}
			return nil, fmt.Errorf("Music helper unavailable: %w", err)
		}
		if line[0] != '!' {
			return line, nil
		}
		code := strings.TrimSpace(string(line[1:]))
		op := req.operation
		if op == readPlayer && code == "changed" {
			return []byte("Music playback changed during read"), errors.New("unstable playback")
		}
		if op == lookupPlaylist {
			switch code {
			case "-1728":
				return []byte("Can't get user playlist (-1728)"), errors.New("playlist not found")
			case "-1700", "-1701":
				return nil, errUseScript
			}
		}
		// An older Music dictionary may omit fields or use an unknown enumeration.
		if (op == readDevices || op == readPlayer) && (code == "-1700" || code == "-1701" || code == "-1728") {
			return nil, errUseScript
		}
		switch code {
		case "-1743", "-1744":
			return []byte("Music automation is not permitted (" + code + ")"), errors.New("Apple Event denied")
		case "-1712":
			return []byte("AppleEvent timed out (-1712)"), errors.New("Music timeout")
		case "-600", "-609", "unsupported":
			return nil, errUseScript
		default:
			return []byte("Music " + op.name() + " read failed (" + code + ")"), errors.New("Apple Event failed")
		}
	}
}
