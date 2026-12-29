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
		return fmt.Errorf(tr("Service nicht erreichbar (%s): %w", "Service unavailable (%s): %w"), serverURL, err)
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
		return errors.New(ErrorText(errors.New(e.Error)))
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
		return protocol.TimerView{}, errors.New(tr("Timer über ID oder Namen auswählen, nicht über #Nummer", "Select a timer by ID or name, not by #number"))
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
					return protocol.TimerView{}, errors.New(tr("Mehrere pausierte Timer; bitte ID angeben", "Multiple paused timers; specify an ID"))
				}
				paused = t
			}
			if paused != nil {
				return *paused, nil
			}
			return protocol.TimerView{}, errors.New(tr("Kein pausierter Timer", "No paused timer"))
		}
		for _, t := range s.Timers {
			if t.ID == s.FocusID && t.Status == "running" {
				return t, nil
			}
		}
		return protocol.TimerView{}, errors.New(tr("kein laufender Haupttimer; bitte Timer-ID angeben", "No running timer; specify a timer ID"))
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
				return protocol.TimerView{}, errors.New(tr("Mehrdeutige Timerauswahl; bitte vollständige ID angeben", "Ambiguous timer selection; specify the full ID"))
			}
			match = t
		}
	}
	if match != nil {
		return *match, nil
	}
	return protocol.TimerView{}, errors.New(tr("Timer nicht gefunden", "Timer not found"))
}
func Run(args []string) error { return RunWithClientOptions(args, Options{}) }

type Options struct {
	Detach      bool // start server timer and exit without opening a TUI
	Local       bool // timer exists only while this client process runs
	KeepRunning bool // when an attached CLI session ends, leave the server timer running
}

func RunWithClientOptions(args []string, opt Options) error {
	if opt.Local && opt.Detach {
		return errors.New(tr("--local und --detach sind unvereinbar: lokale Timer benötigen eine laufende TUI", "--local and --detach are incompatible: local timers require a running TUI"))
	}
	if opt.Local && opt.KeepRunning {
		return errors.New(tr("--keep-running ist nur für Server-Timer möglich", "--keep-running is only available for server timers"))
	}
	if opt.Detach && opt.KeepRunning {
		return errors.New(tr("--detach lässt Timer bereits weiterlaufen; --keep-running ist hier unnötig", "--detach already keeps the timer running; --keep-running is unnecessary"))
	}
	if len(args) == 0 {
		if opt.Detach || opt.KeepRunning {
			return errors.New(tr("--detach / --keep-running benötigen einen direkt gestarteten Timer (Dauer oder 'start Favorit')", "--detach / --keep-running require a directly started timer (duration or 'start favorite')"))
		}
		if !isTerminal() {
			if opt.Local {
				return errors.New(tr("--local benötigt ein interaktives Terminal; ein lokaler Timer würde beim Beenden sofort verschwinden", "--local requires an interactive terminal; a local timer would disappear on exit"))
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
			return errors.New(tr("--local unterstützt nur das Dashboard und direkte Dauerstarts", "--local supports only the dashboard and direct duration starts"))
		}
		if !isTerminal() {
			return errors.New(tr("--local benötigt ein interaktives Terminal; ein lokaler Timer würde beim Beenden sofort verschwinden", "--local requires an interactive terminal; a local timer would disappear on exit"))
		}
	}
	if !direct && (opt.Detach || opt.KeepRunning) {
		return errors.New(tr("--detach und --keep-running gelten nur für den direkten Timerstart", "--detach and --keep-running apply only to direct timer starts"))
	}
	if direct {
		if parseErr != nil {
			return parseErr
		}
		if command == "run" && parsed.Shortcut != "" {
			return errors.New(tr("run benötigt eine explizite Dauer", "run requires an explicit duration"))
		}
		if command == "repeat" && len(args) != 1 {
			return errors.New(tr("Syntax: nexttimer repeat", "Usage: nexttimer repeat"))
		}
		if command == "start" && len(args) < 2 {
			return errors.New(tr("Syntax: nexttimer start <Favoritenname, ID oder #Nummer>", "Usage: nexttimer start <favorite name, ID or #number>"))
		}
		if opt.Local {
			return runTUILocalAttached(parsed.Duration, parsed.Name)
		}
		if !opt.Detach && !isTerminal() {
			return errors.New(tr("ohne interaktives Terminal bitte --detach verwenden", "Use --detach without an interactive terminal"))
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
		fmt.Fprintln(tw, tr("FOKUS\tID\tNAME\tREST\tSTATUS", "FOCUS\tID\tNAME\tREMAINING\tSTATUS"))
		for _, t := range s.Timers {
			focus := ""
			if t.ID == s.FocusID {
				focus = "▶"
			}
			rem := remaining(t, time.UnixMilli(s.ServerNowMS))
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", focus, t.ID, t.Name, formatClock(rem), watchStatus(t.Status))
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
		return watch(selector)
	case "stop-next":
		if len(args) != 1 {
			return errors.New(tr("Syntax: nexttimer stop-next", "Usage: nexttimer stop-next"))
		}
		// A 204 response (no running timer) is success as well as 200.
		// No client-side target lookup or response decoding is needed.
		return request("POST", "/api/timers/next/stop", nil, nil)
	case "pause", "resume", "stop":
		if len(args) > 2 {
			return errors.New(tr("Zu viele Argumente", "Too many arguments"))
		}
		selector := ""
		if len(args) == 2 {
			selector = args[1]
		}
		if strings.HasPrefix(selector, "#") {
			return errors.New(tr("Timer über ID oder Namen auswählen, nicht über #Nummer", "Select a timer by ID or name, not by #number"))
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
			return errors.New(tr("Syntax: timer add +5m [ID] (oder -2m)", "Usage: nexttimer add +5m [ID] (or -2m)"))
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
			return errors.New(tr("Zu viele Argumente", "Too many arguments"))
		}
		if len(args) > 1 {
			selector = args[1]
		}
		return adjust(command, selector)
	}
	usage()
	return fmt.Errorf(tr("unbekannter Befehl: %s", "Unknown command: %s"), command)
}

func startServerTimer(path string, payload any, opt Options) error {
	var t protocol.TimerView
	if err := request("POST", path, payload, &t); err != nil {
		return err
	}
	fmt.Printf(tr("Gestartet: %s (%s), ID %s\n", "Started: %s (%s), ID %s\n"), t.Name, formatClock(time.Duration(t.DurationMS)*time.Millisecond), t.ID)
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
			return errors.New(tr("lokaler Favorit benötigt eine laufende TUI ohne --detach oder --keep-running", "A local favorite requires a running TUI without --detach or --keep-running"))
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
		return errors.New(tr("Nur ein Vorzeichen für Zeitänderung erlaubt", "Only one sign is allowed for time adjustment"))
	}
	if _, err := parseDuration(magnitude); err != nil {
		return err
	}
	value = sign + magnitude
	if strings.HasPrefix(selector, "#") {
		return errors.New(tr("Timer über ID oder Namen auswählen, nicht über #Nummer", "Select a timer by ID or name, not by #number"))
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
	fmt.Printf(tr("Zeitänderung %s: %s\n", "Time adjustment %s: %s\n"), t.Name, value)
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
				group = tr("Standard", "Default")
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
			return errors.New(tr("Syntax: timer favorite add <Dauer> <Name>", "Usage: nexttimer favorite add <duration> <name>"))
		}
		parsed, err := protocol.ParseQuickInput(strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		if parsed.Shortcut != "" || parsed.Name == "" {
			return errors.New(tr("Syntax: nexttimer favorite add <Dauer> <Name>", "Usage: nexttimer favorite add <duration> <name>"))
		}
		var t protocol.Template
		if err := request("POST", "/api/templates", map[string]string{"duration": parsed.Duration.String(), "name": parsed.Name}, &t); err != nil {
			return err
		}
		fmt.Printf(tr("Favorit gespeichert: %s (%s)\n", "Favorite saved: %s (%s)\n"), t.Name, t.Duration)
		return nil
	case "rm", "remove", "delete":
		if len(args) < 2 {
			return errors.New(tr("Syntax: timer favorite rm <Name oder ID>", "Usage: nexttimer favorite rm <name or ID>"))
		}
		name := strings.Join(args[1:], " ")
		if strings.HasPrefix(name, "#") {
			return errors.New(tr("Favoriten zum Löschen per vollständiger ID oder eindeutigem Namen auswählen", "Select favorites for deletion by full ID or unique name"))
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
		fmt.Printf(tr("Favorit entfernt: %s\n", "Favorite removed: %s\n"), t.Name)
		return nil
	}
	return errors.New(tr("Unbekannter Favoriten-Befehl", "Unknown favorite command"))
}
func usage() {
	fmt.Print(tr(`NextTimer – zentraler Countdown-Service

Service:
  nexttimer-server [--listen 127.0.0.1:8080] [--awtrix http://IP]
  nexttimer-server service install|uninstall|status
  nexttimer-server config path|show|check|init

CLI (TIMER_URL=http://HOST:8080 oder nexttimer --url http://HOST:8080):
  nexttimer --lang de|en               Sprache (vor System-Locale)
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
  nexttimer watch [ID]                 Live-Anzeige (TUI, bei Umleitung kompakt)
  nexttimer watch --compact            Kompakte Live-Zeile (auch bei Umleitung)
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
`, `NextTimer – central countdown service

Service:
  nexttimer-server [--listen 127.0.0.1:8080] [--awtrix http://IP]
  nexttimer-server service install|uninstall|status
  nexttimer-server config path|show|check|init

CLI (TIMER_URL=http://HOST:8080 or nexttimer --url http://HOST:8080):
  nexttimer --lang de|en                     Language (overrides system locale)
  nexttimer config set-url http://HOST:8080  Save server address (XDG)
  nexttimer config url                      Show active server address
  nexttimer --detach 10m Coffee             Start on server and exit immediately
  nexttimer --detach start Coffee           Start favorite on server without TUI
  nexttimer --keep-running 10m Coffee       Focus mode; keep timer running on exit
  nexttimer --local 10m Coffee              Start local timer without server (TUI)
  nexttimer --local --detach ...            Not possible: client must stay running
  nexttimer 10m [Name]                      Focus mode; stop owned timer on exit
  nexttimer                                 Interactive terminal (Bubble Tea)
  nexttimer ls                              List timers and current focus
  nexttimer watch [ID]                      Live display (TUI, compact when piped)
  nexttimer watch --compact [ID]            Compact live line
  nexttimer run 10m [Name]                   Same as direct timer start
  nexttimer pause [ID|Name]                  Pause
  nexttimer resume [ID]                     Resume
  nexttimer stop [ID]                       Stop
  nexttimer stop-next                       Stop next running server timer
  nexttimer --detach repeat                 Repeat last completed timer
  nexttimer --detach '#3'                   Start assigned favorite
  nexttimer 1h 30m Workshop                 Multi-part duration
  nexttimer +5m [ID]                        Extend time
  nexttimer -2m [ID]                        Reduce time
  nexttimer favorite add 25m Pomodoro       Save favorite
  nexttimer favorites                       List favorites
  nexttimer start Pomodoro                  Start favorite + focus (auto-stop)
  TUI: n, !5m Coffee                        Start a local timer without server
  TUI: n, 5m Coffee, Alt+Enter               Start and stay in overview
  nexttimer favorite rm Pomodoro            Remove favorite

A directly started CLI timer is stopped by default on Esc, q or Ctrl+C.
Use --keep-running to leave it running; --detach does not open a TUI.
A naturally expired timer is not stopped again.
`))
}
