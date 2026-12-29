package server

import (
	"errors"
	"sort"
	"strings"
	"time"
)

// The empty group is the implicit default group; other names are case-insensitively unique.
func cleanGroup(group string) (string, error) {
	group = strings.TrimSpace(group)
	if strings.EqualFold(group, "Standard") {
		return "", nil
	}
	if len([]rune(group)) > 48 {
		return "", errors.New("Gruppenname zu lang (max. 48 Zeichen)")
	}
	for _, ch := range group {
		if ch < 32 || ch == 127 {
			return "", errors.New("Ungültiger Gruppenname")
		}
	}
	return group, nil
}

func sameGroup(a, b string) bool { return strings.EqualFold(a, b) }

// Persist creation order as metadata on member templates. Groups have no independent
// lifecycle: removing their last member automatically removes them.
func (s *Service) groupInfoLocked(name string) (string, int, bool) {
	for _, t := range s.templates {
		if name != "" && sameGroup(t.Group, name) {
			return t.Group, t.GroupOrder, true
		}
	}
	return "", 0, false
}
func (s *Service) newGroupOrderLocked() int {
	order := 0
	for _, t := range s.templates {
		if t.GroupOrder > order {
			order = t.GroupOrder
		}
	}
	return order + 1
}
func orderGroups(list []Template) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Group == "" {
			return false
		}
		if b.Group == "" {
			return true
		}
		return a.GroupOrder < b.GroupOrder
	})
}
func groupNames(list []Template) []string {
	names := []string{}
	seen := map[string]bool{}
	for _, t := range list {
		key := strings.ToLower(t.Group)
		if t.Group != "" && !seen[key] {
			seen[key] = true
			names = append(names, t.Group)
		}
	}
	return names
}

// validateTemplateShortcut enforces a globally unique optional #1–#0 binding.
func validateTemplateShortcut(shortcut string, templates []Template, exceptID string) error {
	if shortcut == "" {
		return nil
	}
	if len(shortcut) != 1 || shortcut[0] < '0' || shortcut[0] > '9' {
		return errors.New("Schnellstart muss eine Ziffer von 0 bis 9 sein")
	}
	for _, t := range templates {
		if t.ID != exceptID && t.Shortcut == shortcut {
			return errors.New("Diese Schnellstart-Nummer ist bereits vergeben")
		}
	}
	return nil
}

func (s *Service) AddTemplate(name, duration string) (Template, error) {
	return s.AddTemplateConfigured(Template{Name: name, Duration: duration})
}
func (s *Service) AddTemplateConfigured(opts Template) (Template, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, err := s.prepareTemplateLocked(opts, "")
	if err != nil {
		return Template{}, err
	}
	item.ID = id("f")
	list := append(append([]Template{}, s.templates...), item)
	orderGroups(list)
	if err = s.saveTemplatesLocked(list); err != nil {
		return Template{}, err
	}
	s.publishLocked("template_added", nil, time.Now())
	return item, nil
}

// ReorderTemplates persists the visual order for every client. An exact ID set is
// required so that a stale browser cannot accidentally erase newly added favorites.
func (s *Service) ReorderTemplates(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(ids) != len(s.templates) {
		return errors.New("Favoriten wurden verändert; bitte Ansicht aktualisieren")
	}
	byID := make(map[string]Template, len(s.templates))
	for _, t := range s.templates {
		byID[t.ID] = t
	}
	ordered := make([]Template, 0, len(ids))
	for _, id := range ids {
		t, found := byID[id]
		if !found {
			return errors.New("Unbekannter oder doppelter Favorit")
		}
		ordered = append(ordered, t)
		delete(byID, id)
	}
	if len(byID) != 0 {
		return errors.New("Nicht alle Favoriten enthalten")
	}
	// Reject attempts to move a favorite outside its group or reorder group blocks.
	check := append([]Template{}, ordered...)
	orderGroups(check)
	for i := range ordered {
		if ordered[i].ID != check[i].ID {
			return errors.New("Favoriten können nur innerhalb ihrer Gruppe sortiert werden")
		}
	}
	if err := s.saveTemplatesLocked(ordered); err != nil {
		return err
	}
	s.publishLocked("templates_reordered", nil, time.Now())
	return nil
}

// ReorderGroups stores the order of non-default groups by updating the
// group_order metadata of every member. The implicit default group stays last.
// IDs of favorites and their order within each group are left unchanged.
func (s *Service) ReorderGroups(names []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := groupNames(s.templates)
	if len(names) != len(current) {
		return errors.New("Gruppen wurden verändert; bitte Ansicht aktualisieren")
	}
	canonical := make(map[string]string, len(current))
	for _, name := range current {
		canonical[strings.ToLower(name)] = name
	}
	positions := make(map[string]int, len(names))
	for i, name := range names {
		key := strings.ToLower(strings.TrimSpace(name))
		if _, ok := canonical[key]; !ok {
			return errors.New("Unbekannte Gruppe")
		}
		if _, exists := positions[key]; exists {
			return errors.New("Doppelte Gruppe")
		}
		positions[key] = i + 1
	}
	list := append([]Template{}, s.templates...)
	for i := range list {
		if list[i].Group != "" {
			list[i].GroupOrder = positions[strings.ToLower(list[i].Group)]
		}
	}
	orderGroups(list)
	if err := s.saveTemplatesLocked(list); err != nil {
		return err
	}
	s.publishLocked("groups_reordered", nil, time.Now())
	return nil
}

func (s *Service) UpdateTemplate(id, name, duration string) (Template, error) {
	return s.UpdateTemplateConfigured(id, Template{Name: name, Duration: duration})
}
func (s *Service) UpdateTemplateConfigured(id string, opts Template) (Template, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := -1
	for i, t := range s.templates {
		if t.ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return Template{}, errors.New("Vorlage nicht gefunden")
	}
	item, err := s.prepareTemplateLocked(opts, id)
	if err != nil {
		return Template{}, err
	}
	list := append([]Template{}, s.templates...)
	if sameGroup(item.Group, list[index].Group) {
		list[index] = item
	} else {
		list = append(list[:index], list[index+1:]...)
		list = append(list, item)
	}
	orderGroups(list)
	if err := s.saveTemplatesLocked(list); err != nil {
		return Template{}, err
	}
	s.publishLocked("template_updated", nil, time.Now())
	return item, nil
}

func (s *Service) DeleteTemplate(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := make([]Template, 0, len(s.templates))
	found := false
	for _, t := range s.templates {
		if t.ID == id {
			found = true
		} else {
			list = append(list, t)
		}
	}
	if !found {
		return errors.New("Vorlage nicht gefunden")
	}
	if err := s.saveTemplatesLocked(list); err != nil {
		return err
	}
	s.publishLocked("template_deleted", nil, time.Now())
	return nil
}

// RenameGroup updates all affected templates while retaining their creation order.
// Empty/default groups cannot be renamed; groups automatically vanish when empty.
func (s *Service) RenameGroup(oldName, newName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	oldName = strings.TrimSpace(oldName)
	newName, err := cleanGroup(newName)
	if err != nil {
		return err
	}
	if oldName == "" || strings.EqualFold(oldName, "Standard") || newName == "" {
		return errors.New("Die Standardgruppe kann nicht umbenannt werden")
	}
	found := false
	for _, t := range s.templates {
		if sameGroup(t.Group, oldName) {
			found = true
		} else if sameGroup(t.Group, newName) {
			return errors.New("Gruppenname bereits vergeben")
		}
	}
	if !found {
		return errors.New("Gruppe nicht gefunden")
	}
	list := append([]Template{}, s.templates...)
	for i := range list {
		if sameGroup(list[i].Group, oldName) {
			list[i].Group = newName
		}
	}
	if err := s.saveTemplatesLocked(list); err != nil {
		return err
	}
	s.publishLocked("group_renamed", nil, time.Now())
	return nil
}

func (s *Service) prepareTemplateLocked(opts Template, exceptID string) (Template, error) {
	if err := validateBrowserAlarm(opts.Alarm); err != nil {
		return Template{}, err
	}
	name, duration := opts.Name, opts.Duration

	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 80 {
		return Template{}, errors.New("Vorlagenname muss 1-80 Zeichen haben")
	}
	d, err := parseDuration(duration)
	if err != nil {
		return Template{}, err
	}
	group, err := cleanGroup(opts.Group)
	if err != nil {
		return Template{}, err
	}
	for _, t := range s.templates {
		if t.ID != exceptID && strings.EqualFold(t.Name, name) && sameGroup(t.Group, group) {
			return Template{}, errors.New("Name in dieser Gruppe bereits vergeben")
		}
	}
	if err := validateTemplateShortcut(opts.Shortcut, s.templates, exceptID); err != nil {
		return Template{}, err
	}
	opts.ID, opts.Name, opts.Duration = exceptID, name, d.String()
	opts.Group, opts.GroupOrder = group, 0
	if group != "" {
		if existing, position, ok := s.groupInfoLocked(group); ok {
			opts.Group, opts.GroupOrder = existing, position
		} else {
			opts.GroupOrder = s.newGroupOrderLocked()
		}
	}
	return opts, nil
}
