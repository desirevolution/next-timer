package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/desirevolution/next-timer/internal/protocol"
)

var client = &http.Client{Timeout: 4 * time.Second}

func SetServerURL(raw string) { serverURL = strings.TrimRight(raw, "/") }

var serverURL = strings.TrimRight(env("TIMER_URL", "http://127.0.0.1:8080"), "/")

func request(method, path string, payload any, out any) error {
	return requestContext(context.Background(), method, path, payload, out)
}
func requestContext(ctx context.Context, method, path string, payload any, out any) error {
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, serverURL+path, body)
	if err != nil {
		return err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Service nicht erreichbar (%s): %w", serverURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return errors.New(e.Error)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func state() (protocol.Snapshot, error) { return stateContext(context.Background()) }
func stateContext(ctx context.Context) (protocol.Snapshot, error) {
	var s protocol.Snapshot
	err := requestContext(ctx, "GET", "/api/state", nil, &s)
	return s, err
}
func mainTimer(s protocol.Snapshot, selector string, allowPaused bool) (protocol.TimerView, error) {
	if strings.HasPrefix(selector, "#") {
		return protocol.TimerView{}, errors.New("Timer über ID oder Namen auswählen, nicht über #Nummer")
	}
	if selector == "" || selector == "focus" {
		if allowPaused {
			var paused *protocol.TimerView
			for i := range s.Timers {
				t := &s.Timers[i]
				if t.Status != "paused" {
					continue
				}
				if paused != nil {
					return protocol.TimerView{}, errors.New("Mehrere pausierte Timer; bitte ID angeben")
				}
				paused = t
			}
			if paused != nil {
				return *paused, nil
			}
			return protocol.TimerView{}, errors.New("Kein pausierter Timer")
		}
		for _, t := range s.Timers {
			if t.ID == s.FocusID && t.Status == "running" {
				return t, nil
			}
		}
		return protocol.TimerView{}, errors.New("kein laufender Haupttimer; bitte Timer-ID angeben")
	}
	// Full IDs take precedence over names and prefixes regardless of order.
	for _, t := range s.Timers {
		if t.ID == selector {
			return t, nil
		}
	}
	var match *protocol.TimerView
	for i := range s.Timers {
		t := &s.Timers[i]
		if strings.EqualFold(t.Name, selector) || (selector != "" && strings.HasPrefix(strings.ToLower(t.ID), strings.ToLower(selector))) {
			if match != nil {
				return protocol.TimerView{}, errors.New("Mehrdeutige Timerauswahl; bitte vollständige ID angeben")
			}
			match = t
		}
	}
	if match != nil {
		return *match, nil
	}
	return protocol.TimerView{}, errors.New("Timer nicht gefunden")
}
func Run(args []string) error { return RunWithClientOptions(args, Options{}) }

type Options struct {
	Detach      bool // start server timer and exit without opening a TUI
	Local       bool // timer exists only while this client process runs
	KeepRunning bool // when an attached CLI session ends, leave the server timer running
}

func RunWithClientOptions(args []string, opt Options) error {
	if opt.Local && opt.Detach {
		return errors.New("--local und --detach sind unvereinbar: lokale Timer benötigen eine laufende TUI")
	}
	if opt.Local && opt.KeepRunning {
		return errors.New("--keep-running ist nur für Server-Timer möglich")
	}
	if opt.Detach && opt.KeepRunning {
		return errors.New("--detach lässt Timer bereits weiterlaufen; --keep-running ist hier unnötig")
	}
	if len(args) == 0 {
		if opt.Detach || opt.KeepRunning {
			return errors.New("--detach / --keep-running benötigen einen direkt gestarteten Timer (Dauer oder 'start Favorit')")
		}
		if !isTerminal() {
			if opt.Local {
				return errors.New("--local benötigt ein interaktives Terminal; ein lokaler Timer würde beim Beenden sofort verschwinden")
			}
			usage()
			return nil
		}
		if opt.Local {
			return runTUILocal(0, "", false)
		}
		return runTUI()
	}
	command := strings.TrimSpace(args[0])
	if opt.Local && (command == "help" || command == "-h" || command == "--help") {
		usage()
		return nil
	}
	// A duration, run, start and repeat enter the same start path. Signed
	// inputs remain adjustments; # always denotes a configured shortcut.
	direct := command == "run" || command == "start" || command == "repeat"
	quick := !direct && (strings.HasPrefix(command, "#") || (len(command) > 0 && command[0] >= '0' && command[0] <= '9'))
	direct = direct || quick
	var parsed protocol.QuickInput
	var parseErr error
	if command == "run" {
		parsed, parseErr = protocol.ParseQuickInput(strings.Join(args[1:], " "))
	} else if quick {
		parsed, parseErr = protocol.ParseQuickInput(strings.Join(args, " "))
	}
	if opt.Local {
		if !(quick || command == "run") || parseErr != nil || parsed.Shortcut != "" {
			return errors.New("--local unterstützt nur das Dashboard und direkte Dauerstarts")
		}
		if !isTerminal() {
			return errors.New("--local benötigt ein interaktives Terminal; ein lokaler Timer würde beim Beenden sofort verschwinden")
		}
	}
	if !direct && (opt.Detach || opt.KeepRunning) {
		return errors.New("--detach und --keep-running gelten nur für den direkten Timerstart")
	}
	if direct {
		if parseErr != nil {
			return parseErr
		}
		if command == "run" && parsed.Shortcut != "" {
			return errors.New("run benötigt eine explizite Dauer")
		}
		if command == "repeat" && len(args) != 1 {
			return errors.New("Syntax: nexttimer repeat")
		}
		if command == "start" && len(args) < 2 {
			return errors.New("Syntax: nexttimer start <Favoritenname, ID oder #Nummer>")
		}
		if opt.Local {
			return runTUILocalAttached(parsed.Duration, parsed.Name)
		}
		if !opt.Detach && !isTerminal() {
			return errors.New("ohne interaktives Terminal bitte --detach verwenden")
		}
		if command == "repeat" {
			return startServerTimer("/api/repeat", nil, opt)
		}
		if command == "start" || parsed.Shortcut != "" {
			selector := "#" + parsed.Shortcut
			if command == "start" {
				selector = strings.Join(args[1:], " ")
			}
			return startFavorite(selector, opt)
		}
		return startServerTimer("/api/timers", map[string]string{"name": parsed.Name, "duration": parsed.Duration.String()}, opt)
	}
	switch command {
	case "help", "-h", "--help":
		usage()
		return nil
	case "ls", "list":
		s, err := state()
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "FOKUS\tID\tNAME\tREST\tSTATUS")
		for _, t := range s.Timers {
			focus := ""
			if t.ID == s.FocusID {
				focus = "▶"
			}
			rem := remaining(t, time.UnixMilli(s.ServerNowMS))
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", focus, t.ID, t.Name, formatClock(rem), t.Status)
		}
		return tw.Flush()
	case "watch":
		selector, compact, err := watchArgs(args[1:])
		if err != nil {
			return err
		}
		if !compact && isTerminal() {
			return runTUIWatch(selector)
		}
		return watch(selector, compact)
	case "stop-next":
		if len(args) != 1 {
			return errors.New("Syntax: nexttimer stop-next")
		}
		// A 204 response (no running timer) is success as well as 200.
		// No client-side target lookup or response decoding is needed.
		return request("POST", "/api/timers/next/stop", nil, nil)
	case "pause", "resume", "stop":
		if len(args) > 2 {
			return errors.New("Zu viele Argumente")
		}
		selector := ""
		if len(args) == 2 {
			selector = args[1]
		}
		if strings.HasPrefix(selector, "#") {
			return errors.New("Timer über ID oder Namen auswählen, nicht über #Nummer")
		}
		s, err := state()
		if err != nil {
			return err
		}
		t, err := mainTimer(s, selector, command == "resume")
		if err != nil {
			return err
		}
		if err = request("POST", "/api/timers/"+url.PathEscape(t.ID)+"/"+command, nil, nil); err != nil {
			return err
		}
		fmt.Printf("%s: %s\n", command, t.Name)
		return nil
	case "add", "adjust", "+":
		if len(args) < 2 || len(args) > 3 {
			return errors.New("Syntax: timer add +5m [ID] (oder -2m)")
		}
		selector := ""
		if len(args) == 3 {
			selector = args[2]
		}
		return adjust(args[1], selector)
	case "favorite", "favorites":
		return favorite(args[1:])
	}
	if strings.HasPrefix(command, "+") || strings.HasPrefix(command, "-") {
		selector := ""
		if len(args) > 2 {
			return errors.New("Zu viele Argumente")
		}
		if len(args) > 1 {
			selector = args[1]
		}
		return adjust(command, selector)
	}
	usage()
	return fmt.Errorf("unbekannter Befehl: %s", command)
}

func startServerTimer(path string, payload any, opt Options) error {
	var t protocol.TimerView
	if err := request("POST", path, payload, &t); err != nil {
		return err
	}
	fmt.Printf("Gestartet: %s (%s), ID %s\n", t.Name, formatClock(time.Duration(t.DurationMS)*time.Millisecond), t.ID)
	if opt.Detach {
		return nil
	}
	return runTUIAttached(t.ID, opt.KeepRunning)
}

func startFavorite(selector string, opt Options) error {
	selector = strings.TrimSpace(selector)
	if strings.HasPrefix(selector, "#") {
		if _, err := protocol.ParseQuickInput(selector); err != nil {
			return err
		}
		if opt.Detach {
			return startServerTimer("/api/timers/quick", map[string]string{"input": selector}, opt)
		}
	}

	// Read the template to preserve client-only favorites. Server shortcuts
	// are resolved again atomically by the server, not by list position.
	s, err := state()
	if err != nil {
		return err
	}
	chosen, err := favoriteBySelector(s.Templates, selector)
	if err != nil {
		return err
	}
	if chosen.BrowserOnly {
		if opt.Detach || opt.KeepRunning {
			return errors.New("lokaler Favorit benötigt eine laufende TUI ohne --detach oder --keep-running")
		}
		duration, err := parseDuration(chosen.Duration)
		if err != nil {
			return err
		}
		return runTUILocalAttached(duration, chosen.Name)
	}
	if strings.HasPrefix(selector, "#") {
		return startServerTimer("/api/timers/quick", map[string]string{"input": selector}, opt)
	}
	return startServerTimer("/api/timers", map[string]string{"template_id": chosen.ID}, opt)
}

func remaining(t protocol.TimerView, now time.Time) time.Duration {
	if t.Status == "running" {
		d := time.UnixMilli(t.DeadlineMS).Sub(now)
		if d < 0 {
			return 0
		}
		return d
	}
	return time.Duration(t.RemainingMS) * time.Millisecond
}
func adjust(value, selector string) error {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "-") && !strings.HasPrefix(value, "+") {
		value = "+" + value
	}
	sign := value[:1]
	magnitude := strings.Join(strings.Fields(value[1:]), "")
	if strings.HasPrefix(magnitude, "+") || strings.HasPrefix(magnitude, "-") {
		return errors.New("Nur ein Vorzeichen für Zeitänderung erlaubt")
	}
	if _, err := parseDuration(magnitude); err != nil {
		return err
	}
	value = sign + magnitude
	if strings.HasPrefix(selector, "#") {
		return errors.New("Timer über ID oder Namen auswählen, nicht über #Nummer")
	}
	s, err := state()
	if err != nil {
		return err
	}
	t, err := mainTimer(s, selector, false)
	if err != nil {
		return err
	}
	if err = request("POST", "/api/timers/"+url.PathEscape(t.ID)+"/adjust", map[string]string{"delta": value}, nil); err != nil {
		return err
	}
	fmt.Printf("Zeitänderung %s: %s\n", t.Name, value)
	return nil
}
func favorite(args []string) error {
	if len(args) == 0 || args[0] == "ls" || args[0] == "list" {
		s, err := state()
		if err != nil {
			return err
		}
		for _, t := range s.Templates {
			group := t.Group
			if group == "" {
				group = "Standard"
			}
			shortcut := "—"
			if t.Shortcut != "" {
				shortcut = "#" + t.Shortcut
			}
			fmt.Printf("%-4s %-22s %-10s %-16s %s\n", shortcut, t.Name, t.Duration, group, t.ID)
		}
		return nil
	}
	switch args[0] {
	case "add":
		if len(args) < 3 {
			return errors.New("Syntax: timer favorite add <Dauer> <Name>")
		}
		parsed, err := protocol.ParseQuickInput(strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		if parsed.Shortcut != "" || parsed.Name == "" {
			return errors.New("Syntax: nexttimer favorite add <Dauer> <Name>")
		}
		var t protocol.Template
		if err := request("POST", "/api/templates", map[string]string{"duration": parsed.Duration.String(), "name": parsed.Name}, &t); err != nil {
			return err
		}
		fmt.Printf("Favorit gespeichert: %s (%s)\n", t.Name, t.Duration)
		return nil
	case "rm", "remove", "delete":
		if len(args) < 2 {
			return errors.New("Syntax: timer favorite rm <Name oder ID>")
		}
		name := strings.Join(args[1:], " ")
		if strings.HasPrefix(name, "#") {
			return errors.New("Favoriten zum Löschen per vollständiger ID oder eindeutigem Namen auswählen")
		}
		s, err := state()
		if err != nil {
			return err
		}

		t, err := favoriteBySelector(s.Templates, name)
		if err != nil {
			return err
		}
		if err := request("DELETE", "/api/templates/"+url.PathEscape(t.ID), nil, nil); err != nil {
			return err
		}
		fmt.Printf("Favorit entfernt: %s\n", t.Name)
		return nil
	}
	return errors.New("Unbekannter Favoriten-Befehl")
}
func usage() {
	fmt.Print(`NextTimer – zentraler Countdown-Service

Service:
  nexttimer-server [--listen 127.0.0.1:8080] [--awtrix http://IP]
  nexttimer-server service install|uninstall|status
  nexttimer-server config path|show|check|init

CLI (TIMER_URL=http://HOST:8080 oder nexttimer --url http://HOST:8080):
  nexttimer config set-url http://HOST:8080   Server-Adresse speichern (XDG)
  nexttimer config url                       Aktive Server-Adresse anzeigen
  nexttimer --detach 10m Kaffee              Auf Server starten und sofort beenden
  nexttimer --detach start Kaffee            Favorit auf Server starten, ohne TUI
  nexttimer --keep-running 10m Kaffee        Fokusmodus; bei Verlassen weiterlaufen lassen
  nexttimer --local 10m Kaffee               Lokalen Timer ohne Server starten (TUI)
  nexttimer --local --detach ...             Nicht möglich: Client müsste weiterlaufen
  nexttimer 10m [Name]                 Fokusmodus; bei Verlassen Timer stoppen (Standard)
  nexttimer                            Interaktives Terminal (Bubble Tea)
  nexttimer ls                         Alle Timer und Haupttimer
  nexttimer watch [ID]                 Termdown-ähnliche Live-Anzeige
  nexttimer watch --compact            Kompakter Einzeiler
  nexttimer run 10m [Name]             Wie direkter Timerstart (mit Fokusmodus)
  nexttimer pause [ID|Name]              Pausieren
  nexttimer resume [ID]                Fortsetzen
  nexttimer stop [ID]                  Entfernen
  nexttimer stop-next                  Nächsten laufenden Servertimer stoppen
  nexttimer --detach repeat            Letzten Abschluss wiederholen
  nexttimer --detach '#3'              Zugewiesenen Favoriten starten
  nexttimer 1h 30m Workshop            Mehrteilige Dauer
  nexttimer +5m [ID]                   Zeit verlängern
  nexttimer -2m [ID]                   Zeit verkürzen
  nexttimer favorite add 25m Pomodoro  Vorlage speichern
  nexttimer favorites                  Vorlagen anzeigen
  nexttimer start Pomodoro             Vorlage starten + Fokusmodus (mit Auto-Stop)
  TUI: n, !5m Kaffee                  Lokalen Timer ohne Server erstellen
  TUI: n, 5m Kaffee, Alt+Enter         Timer starten und in Übersicht bleiben
  nexttimer favorite rm Pomodoro       Vorlage löschen

Ein direkt per CLI gestarteter Timer wird bei Esc, q oder Ctrl+C standardmäßig
beendet. Mit --keep-running läuft er beim Verlassen weiter; --detach öffnet
überhaupt keine TUI. Ein natürlich abgelaufener Timer wird nicht erneut gestoppt.
`)
}
