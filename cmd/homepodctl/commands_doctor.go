package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/agisilaos/homepodctl/internal/music"
)

type doctorCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"` // pass|warn|fail
	Message string `json:"message"`
	Tip     string `json:"tip,omitempty"`
}

type doctorReport struct {
	OK        bool          `json:"ok"`
	CheckedAt string        `json:"checkedAt"`
	Checks    []doctorCheck `json:"checks"`
}

func cmdDoctor(ctx context.Context, args []string) {
	flags, positionals, err := parseArgs("doctor", args)
	if err != nil {
		die(err)
	}
	if len(positionals) != 0 {
		die(usageErrf("usage: homepodctl doctor [--json] [--plain]"))
	}
	jsonOut, plain, err := parseOutputFlags(flags)
	if err != nil {
		die(err)
	}
	report := runDoctorChecks(ctx)
	if jsonOut {
		writeJSON(report)
	} else {
		printDoctorReport(report, plain)
	}
	if !report.OK {
		exitCode(exitGeneric)
	}
}

func runDoctorChecks(ctx context.Context) doctorReport {
	return collectDoctorReport(ctx, true)
}

func collectDoctorReport(ctx context.Context, validateSaved bool) doctorReport {
	report := doctorReport{
		OK:        true,
		CheckedAt: time.Now().Format(time.RFC3339),
	}
	add := func(c doctorCheck) {
		if c.Status == "fail" {
			report.OK = false
		}
		report.Checks = append(report.Checks, c)
	}

	if _, err := lookPath("osascript"); err != nil {
		add(doctorCheck{Name: "osascript", Status: "fail", Message: "osascript not found", Tip: "Run `command -v osascript`. If /usr/bin/osascript exists, check that /usr/bin is on PATH."})
	} else {
		add(doctorCheck{Name: "osascript", Status: "pass", Message: "osascript available"})
	}
	if _, err := lookPath("shortcuts"); err != nil {
		add(doctorCheck{Name: "shortcuts", Status: "warn", Message: "shortcuts command not found", Tip: "Run `command -v shortcuts` and check PATH. Native playback needs Shortcuts. AirPlay can still work."})
	} else {
		add(doctorCheck{Name: "shortcuts", Status: "pass", Message: "shortcuts available"})
	}

	checkDoctorConfig(add, validateSaved)
	backendCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := playbackApp.NowPlaying(backendCtx); err != nil {
		connection := inferStatusConnection(err)
		add(doctorCheck{
			Name:    "music-backend",
			Status:  "warn",
			Message: connection.Message,
			Tip:     doctorMusicTip(err, connection),
		})
	} else {
		add(doctorCheck{Name: "music-backend", Status: "pass", Message: "Music backend reachable"})
	}
	return report
}

func doctorMusicTip(err error, connection statusConnection) string {
	var script *music.ScriptError
	switch {
	case errors.Is(err, context.Canceled):
		return "The probe was canceled. Run homepodctl doctor again when ready."
	case connection.Automation == "denied":
		return "In System Settings, check Privacy & Security → Automation for the terminal or app running homepodctl."
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &script) && appleEventTimedOut(strings.ToLower(script.Output)):
		return "Check that Music is responding, then run homepodctl status."
	case connection.Music == "unreachable":
		return "Open Music.app, then run homepodctl status."
	default:
		return "Run homepodctl --verbose doctor for details."
	}
}

func checkDoctorConfig(add func(doctorCheck), validateSaved bool) {
	path, err := configPath()
	if err != nil {
		add(doctorCheck{Name: "config-path", Status: "fail", Message: fmt.Sprintf("cannot resolve config path: %v", err), Tip: "Check that HOME points to your user home directory."})
		return
	}
	add(doctorCheck{Name: "config-path", Status: "pass", Message: path})
	cfg, cfgErr := loadConfigOptional()
	if cfgErr != nil {
		add(doctorCheck{
			Name: "config", Status: "fail", Message: cfgErr.Error(),
			Tip: "Repair the config file or its access permissions, then run `homepodctl config validate`. " +
				"`homepodctl config-init` leaves existing files unchanged. " +
				"To start fresh, move the existing file aside as a backup before running `homepodctl config-init`, then restore your defaults and aliases.",
		})
		return
	}
	if validateSaved {
		if n := len(validateConfigValues(cfg)); n > 0 {
			label := "issues"
			if n == 1 {
				label = "issue"
			}
			add(doctorCheck{Name: "config", Status: "warn", Message: fmt.Sprintf("Saved configuration has %d %s", n, label), Tip: "Run homepodctl config validate to see the affected settings."})
			return
		}
	}
	if len(cfg.Aliases) == 0 {
		add(doctorCheck{Name: "config", Status: "pass", Message: "config defaults available; aliases are optional"})
	} else {
		add(doctorCheck{Name: "config", Status: "pass", Message: fmt.Sprintf("aliases=%d", len(cfg.Aliases))})
	}
}

func printDoctorReport(report doctorReport, plain bool) {
	if plain {
		fmt.Fprintln(checkedOutput{os.Stdout}, "STATUS\tCHECK\tMESSAGE\tTIP")
		for _, c := range report.Checks {
			fmt.Fprintf(checkedOutput{os.Stdout}, "%s\t%s\t%s\t%s\n", c.Status, c.Name, textCell(c.Message), textCell(c.Tip))
		}
		return
	}
	fmt.Fprintf(checkedOutput{os.Stdout}, "doctor ok=%t checked_at=%s\n", report.OK, report.CheckedAt)
	for _, c := range report.Checks {
		if c.Tip != "" {
			fmt.Fprintf(checkedOutput{os.Stdout}, "%s\t%s\t%s (tip: %s)\n", c.Status, c.Name, textCell(c.Message), textCell(c.Tip))
			continue
		}
		fmt.Fprintf(checkedOutput{os.Stdout}, "%s\t%s\t%s\n", c.Status, c.Name, textCell(c.Message))
	}
}
