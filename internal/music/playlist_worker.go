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

type playlistReadError struct{ cause error }

func (e playlistReadError) Error() string { return e.cause.Error() }
func (e playlistReadError) Unwrap() error { return e.cause }

var errUsePlaylistScript = errors.New("use AppleScript playlist reader")

var playlistExec = func(ctx context.Context) ([]byte, error) {
	out, err := playlistReader.read(ctx)
	if errors.Is(err, errUsePlaylistScript) {
		out, err = runAppleScriptExec(ctx, playlistScript)
		if err != nil && ctx.Err() != nil {
			// CommandContext can report only the signal that killed osascript.
			err = errors.Join(ctx.Err(), err)
		}
		return out, err
	}
	if err != nil {
		return out, playlistReadError{err}
	}
	return out, nil
}

var playlistReader = newPlaylistReader(func() (*exec.Cmd, error) {
	// Respect a custom osascript runner when one is configured on PATH.
	if path, _ := exec.LookPath("osascript"); !playlisthelper.Enabled() || (path != "" && path != "/usr/bin/osascript") {
		return nil, errUsePlaylistScript
	}
	return playlisthelper.Command()
})

// The process owns the Apple Event connection, never a library snapshot.
// Exclusive access keeps each request paired with its own response.
type playlistProcess struct {
	command  func() (*exec.Cmd, error)
	gate     chan struct{}
	cmd      *exec.Cmd
	input    io.WriteCloser
	output   *bufio.Reader
	pipe     *os.File
	done     chan struct{}
	sequence uint64
}

func newPlaylistReader(command func() (*exec.Cmd, error)) *playlistProcess {
	return &playlistProcess{command: command, gate: make(chan struct{}, 1)}
}

func (p *playlistProcess) start() error {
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
func (p *playlistProcess) clear() {
	p.pipe.Close()
	p.cmd, p.input, p.output, p.pipe, p.done = nil, nil, nil, nil, nil
}

func (p *playlistProcess) stop() {
	if p.cmd == nil {
		return
	}
	p.input.Close()
	p.cmd.Process.Kill()
	<-p.done
	p.clear()
}

func (p *playlistProcess) shutdown() {
	p.gate <- struct{}{}
	p.stop()
	<-p.gate
}

func (p *playlistProcess) exchange(ctx context.Context) ([]byte, error) {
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
	id := strconv.FormatUint(p.sequence, 10)
	if _, err := io.WriteString(p.input, id+"\n"); err != nil {
		return nil, err
	}
	line, err := p.output.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	replyID, line, ok := bytes.Cut(line, []byte(" "))
	if !ok || string(replyID) != id || len(line) == 0 {
		return nil, errors.New("mismatched playlist helper reply")
	}
	if line[0] == '!' || (line[0] == '[' && json.Valid(line)) {
		return line, nil
	}
	return nil, errors.New("invalid playlist helper reply")
}

func (p *playlistProcess) read(ctx context.Context) ([]byte, error) {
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
		line, err := p.exchange(ctx)
		if ctx.Err() != nil {
			p.stop()
			return nil, ctx.Err()
		}
		if err != nil {
			p.stop()
			if errors.Is(err, errUsePlaylistScript) {
				return nil, err
			}
			if attempt == 0 {
				continue
			}
			return nil, fmt.Errorf("playlist helper unavailable: %w", err)
		}
		if line[0] != '!' {
			return line, nil
		}
		code := strings.TrimSpace(string(line[1:]))
		switch code {
		case "-1743", "-1744":
			return []byte("Music automation is not permitted (" + code + ")"), errors.New("Apple Event denied")
		case "-1712":
			return []byte("AppleEvent timed out (-1712)"), errors.New("Music timeout")
		case "-600", "-609", "unsupported":
			return nil, errUsePlaylistScript
		default:
			return []byte("Music playlist read failed (" + code + ")"), errors.New("Apple Event failed")
		}
	}
}
