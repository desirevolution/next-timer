package client

import (
	"fmt"
	"github.com/desirevolution/next-timer/internal/protocol"
	"math"
	"os"
	"time"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func parseDuration(input string) (time.Duration, error) { return protocol.ParseDuration(input) }
func formatClock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	sec := int64(math.Ceil(d.Seconds()))
	if sec >= 3600 {
		return fmt.Sprintf("%02d:%02d:%02d", sec/3600, (sec/60)%60, sec%60)
	}
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}
