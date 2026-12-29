package client

import (
	"errors"
	"fmt"
	"net/url"
)

// A CLI-started server timer is stopped on exit by default. This cleanup is
// scoped to the exact ID returned by POST /api/timers: unrelated timers are
// never touched. An already finished/stopped timer requires no cleanup.
func stopOwnedServerTimer(id string) error {
	s, err := state()
	if err != nil {
		return fmt.Errorf(tr("Timer %s beim Verlassen nicht überprüfbar; läuft möglicherweise weiter: %w", "Could not verify timer %s on exit; it may still be running: %w"), id, err)
	}
	for _, t := range s.Timers {
		if t.ID != id {
			continue
		}
		if t.Status != "running" && t.Status != "paused" {
			return nil
		}
		if err := request("POST", "/api/timers/"+url.PathEscape(id)+"/stop", nil, nil); err != nil {
			return fmt.Errorf(tr("Timer %s beim Verlassen nicht gestoppt: %w", "Could not stop timer %s on exit: %w"), id, err)
		}
		return nil
	}
	return nil
}

// runAttachedSession performs cleanup even if the TUI exits with an error.
func runAttachedSession(id string, keepRunning bool, run func() error) (err error) {
	if !keepRunning {
		defer func() {
			if stopErr := stopOwnedServerTimer(id); stopErr != nil {
				if err != nil {
					err = errors.Join(err, stopErr)
				} else {
					err = stopErr
				}
			}
		}()
	}
	return run()
}
