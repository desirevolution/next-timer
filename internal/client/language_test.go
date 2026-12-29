package client

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/desirevolution/next-timer/internal/protocol"
)

func TestSystemLanguage(t *testing.T) {
	for _, tc := range []struct{ all, msg, lang, want string }{
		{"", "", "de_DE.UTF-8", "de"},
		{"", "de_AT.UTF-8", "en_US.UTF-8", "de"},
		{"C", "de_DE", "de_DE", "en"},
		{"en_GB", "", "de_DE", "en"},
		{"", "", "fr_FR", "en"},
		{"", "", "", "en"},
	} {
		t.Setenv("LC_ALL", tc.all)
		t.Setenv("LC_MESSAGES", tc.msg)
		t.Setenv("LANG", tc.lang)
		if got := SystemLanguage(); got != tc.want {
			t.Fatalf("%+v: %s", tc, got)
		}
	}
}
func TestEnglishClientTexts(t *testing.T) {
	_ = SetLanguage("en")
	defer SetLanguage("de")
	m := tuiModel{localOnly: true, width: 120, height: 32, now: time.Now()}
	for _, tc := range []struct {
		mode tuiMode
		want string
	}{{overviewMode, "Local only"}, {helpMode, "KEYBOARD HELP"}, {newMode, "NEW TIMER"}, {confirmStopMode, "STOP TIMER?"}} {
		m.mode = tc.mode
		if got := renderTUI(m); !strings.Contains(got, tc.want) {
			t.Fatalf("missing %s: %s", tc.want, got)
		}
	}
	if err := RunWithClientOptions([]string{"stop", "5"}, Options{Local: true}); err == nil || !strings.Contains(err.Error(), "supports only") {
		t.Fatalf("untranslated error: %v", err)
	}
	_, err := protocol.ParseQuickInput("0s Coffee")
	if got := ErrorText(err); !strings.Contains(got, "Duration must") {
		t.Fatal(got)
	}
	if got := ErrorText(errors.New("custom Kaffee")); got != "custom Kaffee" {
		t.Fatal(got)
	}
	if SetLanguage("fr") == nil {
		t.Fatal("unsupported language accepted")
	}
}

// Existing regression tests assert German presentation text.
func TestMain(m *testing.M) { _ = SetLanguage("de"); os.Exit(m.Run()) }
