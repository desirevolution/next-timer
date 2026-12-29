package client

import (
	"errors"
	"github.com/desirevolution/next-timer/internal/protocol"
	"strings"
)

// favoriteBySelector resolves configured shortcuts, exact IDs and unique names.
// The template's position in the snapshot is never a selector.
func favoriteBySelector(templates []protocol.Template, selector string) (*protocol.Template, error) {
	if strings.HasPrefix(selector, "#") {
		parsed, err := protocol.ParseQuickInput(selector)
		if err != nil {
			return nil, err
		}
		for i := range templates {
			if templates[i].Shortcut == parsed.Shortcut {
				return &templates[i], nil
			}
		}
		return nil, errors.New("Kein Favorit für " + selector + " zugewiesen")
	}
	for i := range templates {
		if templates[i].ID == selector {
			return &templates[i], nil
		}
	}
	var match *protocol.Template
	for i := range templates {
		if strings.EqualFold(templates[i].Name, selector) {
			if match != nil {
				return nil, errors.New("Favoritenname ist mehrdeutig; bitte vollständige ID oder zugewiesene #Nummer verwenden (siehe nexttimer favorites)")
			}
			match = &templates[i]
		}
	}
	if match == nil {
		return nil, errors.New("Favorit nicht gefunden")
	}
	return match, nil
}
