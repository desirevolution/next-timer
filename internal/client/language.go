package client

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
)

// Language is selected once at process startup. Keeping the switch here avoids
// threading a presentation setting through protocol types and network workers.
var german atomic.Bool

func localeLanguage(locale string) string {
	locale = strings.ToLower(strings.TrimSpace(locale))
	base, _, _ := strings.Cut(locale, ".")
	base, _, _ = strings.Cut(base, "@")
	base = strings.ReplaceAll(base, "-", "_")
	if base == "de" || strings.HasPrefix(base, "de_") {
		return "de"
	}
	return "en"
}

func SystemLanguage() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(key); v != "" {
			return localeLanguage(v)
		}
	}
	return "en"
}

func SetLanguage(lang string) error {
	if lang != "de" && lang != "en" {
		return fmt.Errorf(tr("Ungültiges --lang %q (de oder en)", "Invalid --lang %q (de or en)"), lang)
	}
	german.Store(lang == "de")
	return nil
}

func Text(de, en string) string { return tr(de, en) }
func tr(de, en string) string {
	if german.Load() {
		return de
	}
	return en
}

// The existing server API and shared input parser return German error strings.
// Translate known messages exactly at the client presentation boundary. Never
// rewrite user-provided names, IDs, or arbitrary upstream diagnostics.
func ErrorText(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	if german.Load() {
		for _, p := range [][2]string{
			{"flag provided but not defined: ", "Unbekannte Option: "},
			{"flag needs an argument: ", "Option benötigt einen Wert: "},
			{"invalid boolean value ", "Ungültiger boolescher Wert "},
		} {
			if strings.HasPrefix(s, p[0]) {
				return p[1] + strings.TrimPrefix(s, p[0])
			}
		}
		return s
	}
	if translated, ok := externalErrors[s]; ok {
		return translated
	}
	for _, p := range externalPrefixes {
		if strings.HasPrefix(s, p[0]) {
			return p[1] + strings.TrimPrefix(s, p[0])
		}
	}
	return s
}

var externalPrefixes = [][2]string{
	{"Client-Konfiguration ", "Client configuration "},
	{"bestehende Konfiguration ist ungültig: ", "Existing configuration is invalid: "},
	{"JSON ungültig: ", "Invalid JSON: "},
	{"Kein serverseitiger Favorit für #", "No server favorite assigned to #"},
}

var externalErrors = map[string]string{
	"Dauer muss zwischen 1s und 168h liegen (z.B. 10m, 1h30m)":                                         "Duration must be between 1s and 168h (e.g. 10m, 1h30m)",
	"Favorit mit #1 bis #0 aufrufen.":                                                                  "Use #1 through #0 to start a favorite.",
	"Dauer angeben, z. B. 5m Tee.":                                                                     "Specify a duration, e.g. 5m Tea.",
	"Dauer und Name mit einem Leerzeichen trennen, z. B. 5m Tee.":                                      "Separate duration and name with a space, e.g. 5m Tea.",
	"Name zu lang (maximal 80 Zeichen).":                                                               "Name too long (maximum 80 characters).",
	"Name zu lang (maximal 80 Zeichen)":                                                                "Name too long (maximum 80 characters)",
	"Noch kein beendeter Timer vorhanden":                                                              "No completed timer yet",
	"Browser-Timer müssen lokal im Browser gestartet werden":                                           "Browser timers must be started locally in the browser",
	"Vorlage nicht gefunden":                                                                           "Favorite not found",
	"Vorlagenname muss 1-80 Zeichen haben":                                                             "Favorite name must contain 1–80 characters",
	"Name in dieser Gruppe bereits vergeben":                                                           "Name already used in this group",
	"Favoritenname ist mehrdeutig; bitte Favoriten-ID verwenden":                                       "Ambiguous favorite name; use the favorite ID",
	"Dieser Favorit läuft nur im Browser und kann nicht über den Server oder die CLI gestartet werden": "This favorite runs only in the browser and cannot be started through the server or CLI",
	"Timer nicht gefunden":                                                                             "Timer not found",
	"Timer läuft nicht":                                                                                "Timer is not running",
	"Timer ist nicht pausiert":                                                                         "Timer is not paused",
	"Timer ist bereits abgelaufen":                                                                     "Timer has already expired",
	"Maximale Restzeit: 168h":                                                                          "Maximum remaining time: 168h",
	"Dauer muss zwischen 1s und 168h liegen.":                                                          "Duration must be between 1s and 168h.",
	"Ungültige Aktion":                                                                                 "Invalid action",
	"unbekannte Aktion":                                                                                "Unknown action",
	"nur ein JSON-Objekt erlaubt":                                                                      "Only one JSON object allowed",
	"Server-URL muss http(s)://HOST[:PORT] ohne Pfad, Benutzerinfos oder Parameter sein":               "Server URL must be http(s)://HOST[:PORT] without path, credentials or parameters",
	"Konfiguration muss ein JSON-Objekt sein":                                                          "Configuration must be a JSON object",
	"url muss mit http:// oder https:// beginnen":                                                      "url must start with http:// or https://",
	"listen und data dürfen nicht leer sein":                                                           "listen and data must not be empty",
	"awtrix_url muss eine HTTP(S)-URL sein":                                                            "awtrix_url must be an HTTP(S) URL",
	"alarm_webhook_url muss eine gültige HTTP(S)-URL ohne Benutzerinformationen sein":                  "alarm_webhook_url must be a valid HTTP(S) URL without credentials",
	"awtrix_finish_effect ist ungültig":                                                                "Invalid awtrix_finish_effect",
	"awtrix_finish_effect_speed muss zwischen 0.1 und 10 liegen":                                       "awtrix_finish_effect_speed must be between 0.1 and 10",
	"awtrix_finish_duration muss zwischen 1s und 5m liegen":                                            "awtrix_finish_duration must be between 1s and 5m",
	"awtrix_sync_lead muss zwischen 0ms und 500ms liegen":                                              "awtrix_sync_lead must be between 0ms and 500ms",
	"finished_ttl muss mindestens 5s sein":                                                             "finished_ttl must be at least 5s",
	"Ungültige Lautstärke (0–1)":                                                                       "Invalid volume (0–1)",
	"Ungültiger Alarmton":                                                                              "Invalid alarm sound",
	"Ungültige Alarmwiederholung":                                                                      "Invalid alarm repeat",
	"Gruppenname zu lang (max. 48 Zeichen)":                                                            "Group name too long (maximum 48 characters)",
	"Ungültiger Gruppenname":                                                                           "Invalid group name",
	"Schnellstart muss eine Ziffer von 0 bis 9 sein":                                                   "Shortcut must be a digit from 0 to 9",
	"Diese Schnellstart-Nummer ist bereits vergeben":                                                   "This shortcut is already assigned",
}
