package notify

import (
	"plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/protocol/gen"
)

// Settings are the person's choices in Settings › Notifications, as the policy applies them. The caps are fixed by
// APP_DESIGN 4.12 and are not settings.
type Settings struct {
	// Enabled is the master switch: while it is off nothing is posted, not even the summary.
	Enabled bool
	// SummaryTime is the local time of the daily summary, "HH:MM" (24-hour).
	SummaryTime string
	// SummaryOnlyIfChanged skips the summary of a day on which nothing changed.
	SummaryOnlyIfChanged bool
	// Alerts turns each real-time category on or off. A category missing from the map is on.
	Alerts map[gen.NotificationCategory]bool
	// Muted lists the repositories whose events never alert and are left out of the summary: they wait in Today.
	Muted map[string]bool
}

// alertKeys maps each real-time category to its setting.
var alertKeys = map[gen.NotificationCategory]string{
	gen.NotificationCategorySourceOfTruthBroken: settings.NotificationsAlertSourceOfTruth,
	gen.NotificationCategorySessionDocDebt:      settings.NotificationsAlertSessionDocDebt,
	gen.NotificationCategoryDejaVu:              settings.NotificationsAlertDejaVu,
}

// SettingsFrom builds the policy's settings from resolved values (settings.Map of the service scope) and the
// resolved values of each repository (by repository id). A key missing from a map takes its schema default.
func SettingsFrom(service map[string]any, repos map[string]map[string]any) Settings {
	s := Settings{
		Enabled:              boolOf(service, settings.NotificationsEnabled),
		SummaryTime:          stringOf(service, settings.NotificationsSummaryTime),
		SummaryOnlyIfChanged: boolOf(service, settings.NotificationsSummaryOnlyIfChanged),
		Alerts:               map[gen.NotificationCategory]bool{},
		Muted:                map[string]bool{},
	}
	for c, key := range alertKeys {
		s.Alerts[c] = boolOf(service, key)
	}
	for id, values := range repos {
		if boolOf(values, settings.NotificationsMuted) {
			s.Muted[id] = true
		}
	}
	return s
}

func defaultOf(key string) any {
	if k, ok := settings.Lookup(key); ok {
		return k.Default
	}
	return nil
}

func boolOf(m map[string]any, key string) bool {
	if v, ok := m[key].(bool); ok {
		return v
	}
	v, _ := defaultOf(key).(bool)
	return v
}

func stringOf(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	v, _ := defaultOf(key).(string)
	return v
}

// alertOn reports whether the person allows real-time alerts of category c.
func (s *Settings) alertOn(c gen.NotificationCategory) bool {
	on, set := s.Alerts[c]
	return on || !set
}
