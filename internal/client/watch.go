package client

import (
	"context"
	"errors"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/desirevolution/next-timer/internal/protocol"
)

func watchArgs(args []string) (string, bool, error) {
	var selector string
	compact := false
	for _, arg := range args {
		switch arg {
		case "--compact", "-c":
			compact = true
		case "--big":
			compact = false
		default:
			if strings.HasPrefix(arg, "-") || selector != "" {
				return "", false, errors.New(tr("Syntax: timer watch [--compact] [ID oder Name]", "Usage: nexttimer watch [--compact] [ID or name]"))
			}
			if strings.HasPrefix(arg, "#") {
				return "", false, errors.New(tr("Timer über ID oder Namen auswählen, nicht über #Nummer", "Select a timer by ID or name, not by #number"))
			}
			selector = arg
		}
	}
	return selector, compact, nil
}

func progressBar(fraction float64, width int) string {
	if width < 8 {
		width = 8
	}
	if width > 72 {
		width = 72
	}
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	done := int(float64(width)*fraction + 0.5)
	return "[" + strings.Repeat("█", done) + strings.Repeat("░", width-done) + "]"
}

// A compact watch is a single changing line on a terminal and newline-delimited
// human-readable observations on a pipe. Names are data, not terminal commands.
func terminalWidth() int {
	if n, _, err := term.GetSize(os.Stdout.Fd()); err == nil && n > 0 {
		return n
	}
	if n, _ := strconv.Atoi(os.Getenv("COLUMNS")); n > 0 {
		return n
	}
	return 80
}

func cleanWatchName(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, name)
}

func watchTarget(s protocol.Snapshot, id string, explicit bool) *protocol.TimerView {
	if explicit {
		return findTimer(s, id)
	}
	// Automatic compact watch only follows running timers, never paused ones.
	var best *protocol.TimerView
	for i := range s.Timers {
		t := &s.Timers[i]
		if t.Status != "running" {
			continue
		}
		if best == nil || t.DeadlineMS < best.DeadlineMS ||
			(t.DeadlineMS == best.DeadlineMS && (t.CreatedAtMS < best.CreatedAtMS ||
				(t.CreatedAtMS == best.CreatedAtMS && t.ID < best.ID))) {
			best = t
		}
	}
	return best
}

func watchStatus(status string) string {
	switch status {
	case "running":
		return tr("Läuft", "Running")
	case "paused":
		return tr("Pausiert", "Paused")
	case "finished":
		return tr("Fertig", "Finished")
	case "stopped":
		return tr("Gestoppt", "Stopped")
	default:
		return cleanWatchName(status)
	}
}

func compactFrame(s protocol.Snapshot, id string, explicit bool, mode connectionMode, now time.Time, width int) string {
	t := watchTarget(s, id, explicit)
	connection := strings.TrimPrefix(mode.label(), "● ")
	var frame string
	if t == nil {
		frame = tr("Kein laufender Timer", "No running timer")
		if explicit {
			if id != "" {
				frame = tr("Timer nicht mehr vorhanden – Abschluss unbekannt", "Timer no longer present – completion unknown")
			} else {
				frame = tr("Timer wird geladen …", "Loading timer …")
			}
		}
		if mode != connLive {
			frame = connection + " · " + frame
		}
	} else {
		rem := remaining(*t, now)
		status := watchStatus(t.Status)
		if !mode.online() && t.Status == "running" && rem == 0 {
			status = tr("Bestätigung ausstehend", "Confirmation pending")
		}
		// Keep the clock and status before the name so width limits preferentially
		// shorten names rather than hiding connection/expiry information.
		clock := formatClock(rem)
		if width > 0 && mode != connLive && ansi.StringWidth(clock+"  "+status+" · "+connection) > width {
			if mode == connREST {
				connection = "REST"
			}
			if mode == connConnecting {
				connection = tr("Verbinde", "Connecting")
			}
			if !mode.online() && t.Status == "running" && rem == 0 {
				status = "?"
			}
		}
		frame = clock + "  " + status
		if mode != connLive {
			if width > 0 && ansi.StringWidth(frame+" · "+connection) > width {
				frame += " " + connection
			} else {
				frame += " · " + connection
			}
		}
		frame += "  " + cleanWatchName(t.Name)
	}
	if width > 0 {
		return ansi.Truncate(frame, width, "…")
	}
	return frame
}

func watch(selector string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	tty := term.IsTerminal(os.Stdout.Fd())
	if tty {
		defer fmt.Println()
	}
	ticker := time.NewTicker(125 * time.Millisecond)
	defer ticker.Stop()
	updates := liveSnapshots(ctx, defaultLiveTiming)
	defer func() {
		stop()
		for range updates {
		}
	}()
	var snap protocol.Snapshot
	var skew time.Duration
	mode := connConnecting
	id := ""
	explicit := selector != "" && selector != "focus"
	lastFrame := ""
	render := func() {
		width := 0
		if tty {
			width = terminalWidth()
		}
		frame := compactFrame(snap, id, explicit, mode, time.Now().Add(skew), width)
		if frame == lastFrame {
			return
		}
		lastFrame = frame
		if tty {
			fmt.Printf("\r\x1b[2K%s", frame)
		} else {
			fmt.Println(frame)
		}
	}
	render()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			render()
		case msg, ok := <-updates:
			if !ok {
				return nil
			}
			mode = msg.mode
			if !msg.statusOnly && msg.err == nil {
				snap = msg.snap
				skew = msg.skew()
				if explicit && id == "" {
					t, err := mainTimer(snap, selector, false)
					if err != nil {
						return err
					}
					id = t.ID
				}
			}
			render()
		}
	}
}
