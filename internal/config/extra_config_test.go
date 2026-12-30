package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAlarmWebhookValidation(t *testing.T) {
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"http://localhost:1880/finished", "https://hooks.example.org/timer"} {
		c.AlarmWebhook = raw
		if err := c.Validate(); err != nil {
			t.Errorf("valid url %q rejected: %v", raw, err)
		}
	}
	for _, raw := range []string{"file:///tmp/timer", "http://", "https://username:pass@example.org/finish", "not-a-url"} {
		c.AlarmWebhook = raw
		if err := c.Validate(); err == nil {
			t.Errorf("invalid url %q accepted", raw)
		}
	}
}
func TestAlarmWebhookEnvironment(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("TIMER_ALARM_WEBHOOK_URL", "http://localhost:1880/timer")
	c, _, err := Read()
	if err != nil || c.AlarmWebhook != "http://localhost:1880/timer" {
		t.Fatalf("env override failed: %+v %v", c, err)
	}
}

func TestAlarmWebhookBodyConfig(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("TIMER_ALARM_WEBHOOK_BODY", "true")
	if err := os.Unsetenv("TIMER_ALARM_WEBHOOK_BODY"); err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		c, _, err := Read()
		if err != nil || c.AlarmWebhookBody != want {
			t.Fatalf("body = %t, want %t: %v", c.AlarmWebhookBody, want, err)
		}
	}
	check(true)
	path, err := ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(raw string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"alarm_webhook_url":"http://localhost:1880/timer"}`)
	check(true)
	write(`{"alarm_webhook_body":false}`)
	check(false)
	t.Setenv("TIMER_ALARM_WEBHOOK_BODY", "true")
	check(true)
	write(`{"alarm_webhook_body":true}`)
	t.Setenv("TIMER_ALARM_WEBHOOK_BODY", "false")
	check(false)
	t.Setenv("TIMER_ALARM_WEBHOOK_BODY", "invalid")
	if _, _, err := Read(); err == nil {
		t.Fatal("invalid boolean accepted")
	}
}
