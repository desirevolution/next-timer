package protocol

import (
	"errors"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ParseDuration retains the structured API duration syntax and bounds.
func ParseDuration(input string) (time.Duration, error) {
	d, err := time.ParseDuration(strings.TrimSpace(input))
	if err != nil || d < time.Second || d > 168*time.Hour {
		return 0, errors.New("Dauer muss zwischen 1s und 168h liegen (z.B. 10m, 1h30m)")
	}
	return d, nil
}

// The Go counterpart of ui/js/quick-timer.js. Both parsers are checked
// against scripts/quick-input-cases.json so the REST and browser input agree.
var quickUnit = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?(?:ms|h|m|s)`)

type QuickInput struct {
	Duration time.Duration
	Name     string
	Shortcut string
}

type QuickInputError struct {
	Code    string
	Message string
}

func (e *QuickInputError) Error() string { return e.Message }

func InvalidQuick(code, message string) error {
	return &QuickInputError{Code: code, Message: message}
}

func ParseQuickInput(value string) (QuickInput, error) {
	input := strings.TrimSpace(value)
	if strings.HasPrefix(input, "#") {
		if len(input) == 2 && input[1] >= '0' && input[1] <= '9' {
			return QuickInput{Shortcut: input[1:]}, nil
		}
		return QuickInput{}, InvalidQuick("INVALID_SHORTCUT", "Favorit mit #1 bis #0 aufrufen.")
	}
	if input == "" {
		return QuickInput{}, InvalidQuick("INVALID_DURATION", "Dauer angeben, z. B. 5m Tee.")
	}

	var units strings.Builder
	index := 0
	for index < len(input) {
		beforeSpace := index
		for index < len(input) {
			r, size := utf8.DecodeRuneInString(input[index:])
			if !unicode.IsSpace(r) {
				break
			}
			index += size
		}
		match := quickUnit.FindString(input[index:])
		if match == "" {
			index = beforeSpace // whitespace belongs to the name, not the duration
			break
		}
		units.WriteString(match)
		index += len(match)
		if index < len(input) {
			r, _ := utf8.DecodeRuneInString(input[index:])
			if !unicode.IsSpace(r) && (r < '0' || r > '9') {
				return QuickInput{}, InvalidQuick("INVALID_INPUT", "Dauer und Name mit einem Leerzeichen trennen, z. B. 5m Tee.")
			}
		}
	}

	duration, err := ParseDuration(units.String())
	if err != nil {
		return QuickInput{}, InvalidQuick("INVALID_DURATION", err.Error())
	}
	name := strings.TrimSpace(input[index:])
	if len([]rune(name)) > 80 {
		return QuickInput{}, InvalidQuick("NAME_TOO_LONG", "Name zu lang (maximal 80 Zeichen).")
	}
	// The JS duration parser rounds to whole milliseconds. Match its timer
	// duration rather than letting Go preserve sub-millisecond fractions.
	duration = time.Duration(math.Round(float64(duration)/float64(time.Millisecond))) * time.Millisecond
	return QuickInput{Duration: duration, Name: name}, nil
}
