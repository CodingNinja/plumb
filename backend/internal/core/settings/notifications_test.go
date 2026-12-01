package settings

import "testing"

// The notification keys (APP_DESIGN 4.12): defaults, scopes, and the time kind's validation.
func TestNotificationKeys(t *testing.T) {
	want := map[string]struct {
		scope Scope
		kind  Kind
		def   any
	}{
		NotificationsEnabled:              {ScopeService, KindBool, false},
		NotificationsSummaryTime:          {ScopeService, KindTime, "09:00"},
		NotificationsSummaryOnlyIfChanged: {ScopeService, KindBool, true},
		NotificationsAlertSourceOfTruth:   {ScopeService, KindBool, true},
		NotificationsAlertSessionDocDebt:  {ScopeService, KindBool, true},
		NotificationsAlertDejaVu:          {ScopeService, KindBool, true},
		NotificationsMuted:                {ScopeRepo, KindBool, false},
	}
	for name, w := range want {
		k, ok := Lookup(name)
		if !ok || k.Scope != w.scope || k.Kind != w.kind || !Equal(k.Default, w.def) || k.Reindex {
			t.Errorf("%s = %+v, want scope %s kind %s default %v, no re-index", name, k, w.scope, w.kind, w.def)
		}
	}

	k, _ := Lookup(NotificationsSummaryTime)
	for in, out := range map[string]string{"09:00": "09:00", "9:05": "09:05", "23:59": "23:59", "00:00": "00:00"} {
		if got, err := k.Validate(in); err != nil || got != out {
			t.Errorf("Validate(%q) = %v, %v; want %q", in, got, err, out)
		}
	}
	for _, bad := range []any{"24:00", "12:60", "9", "09:5", "+9:00", "ab:cd", "", 900, true} {
		if _, err := k.Validate(bad); err == nil {
			t.Errorf("Validate(%v) accepted", bad)
		}
	}
	if v, err := k.Parse(" 7:30 "); err != nil || v != "07:30" {
		t.Errorf("Parse = %v, %v", v, err)
	}
	vs := Resolve(ScopeService, Layer{Source: SourceUser, Values: map[string]any{NotificationsSummaryTime: "25:00"}})
	if v := valueOf(vs, NotificationsSummaryTime); v.Value != "09:00" || v.Source != SourceDefault {
		t.Errorf("an invalid stored time = %+v, want the default", v)
	}
}
