// Package settings serves the service settings ops (settings.schema, settings.get, settings.update), the
// settings.changed topic, scopes.index and repos.remove over the runtime's Host, and converts between the one Go
// schema (core/settings) and plumb.v1. The demo host uses the same conversions.
package settings

import (
	"errors"
	"slices"
	"time"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/protocol/gen"
)

// TopicKey is the event key every settings.changed event is published under; subscribers filter by params.
const TopicKey = "settings"

// SchemaResult is settings.schema's answer: every key of the Go schema.
func SchemaResult(now time.Time) *gen.SettingsSchemaResult {
	keys := cs.Schema()
	out := &gen.SettingsSchemaResult{Keys: make([]gen.SettingKey, 0, len(keys)), Meta: meta("schema", now)}
	for i := range keys {
		k := &keys[i]
		out.Keys = append(out.Keys, gen.SettingKey{
			Key: k.Name, Scope: gen.SettingScope(k.Scope), Kind: gen.SettingKind(k.Kind), Values: slices.Clone(k.Values),
			Min: k.Min, Max: k.Max, MaxItems: int64(k.MaxItems), Default: Data(k, k.Default), Reindex: k.Reindex, Description: k.Description,
		})
	}
	return out
}

// Data is a normalised value in plumb.v1's form.
func Data(k *cs.Key, v any) gen.SettingData {
	d := gen.SettingData{Kind: gen.SettingKind(k.Kind)}
	switch k.Kind {
	case cs.KindBool:
		d.Bool, _ = v.(bool)
	case cs.KindInt:
		d.Int = cs.Int(map[string]any{"v": v}, "v")
	case cs.KindEnum, cs.KindTime:
		d.String, _ = v.(string)
	case cs.KindStrings:
		d.Strings, _ = v.([]string)
		if d.Strings == nil {
			d.Strings = []string{}
		}
	}
	return d
}

// Value is a plumb.v1 value as a Go value of the key's kind (not yet validated).
func Value(k *cs.Key, d *gen.SettingData) any {
	switch k.Kind {
	case cs.KindBool:
		return d.Bool
	case cs.KindInt:
		return d.Int
	case cs.KindEnum, cs.KindTime:
		return d.String
	case cs.KindStrings:
		if d.Strings == nil {
			return []string{}
		}
		return d.Strings
	}
	return nil
}

// View is a resolved view in plumb.v1's form.
func View(v *cs.View, now time.Time) *gen.SettingsState {
	out := &gen.SettingsState{
		Scope: gen.SettingScope(v.Scope), RepoID: v.RepoID, Revision: v.Revision, IndexLocation: v.IndexLocation,
		Values: make([]gen.SettingValue, 0, len(v.Values)), Meta: meta(v.Revision, now),
	}
	for _, val := range v.Values {
		k, ok := cs.Lookup(val.Key)
		if !ok {
			continue
		}
		out.Values = append(out.Values, gen.SettingValue{
			Key: val.Key, Value: Data(&k, val.Value), Source: gen.SettingSource(val.Source), Locked: val.Locked,
		})
	}
	return out
}

// Changes converts settings.update's changes. A change of an unknown key is passed on with no value; Plan refuses it.
func Changes(in []gen.SettingChange) []cs.Change {
	out := make([]cs.Change, 0, len(in))
	for i := range in {
		c := &in[i]
		k, ok := cs.Lookup(c.Key)
		if !ok {
			out = append(out, cs.Change{Key: c.Key, Value: struct{}{}})
			continue
		}
		if c.Value == nil {
			out = append(out, cs.Change{Key: c.Key, Reset: true})
			continue
		}
		out = append(out, cs.Change{Key: c.Key, Value: Value(&k, c.Value)})
	}
	return out
}

// MapError turns the errors of core/settings into plumb.v1 errors; others pass through.
func MapError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, cs.ErrConflict):
		return gen.NewApplicationError(gen.PlumbCodeConflict, "error.settings.changed",
			"the settings changed since they were read; read them again", false, nil)
	case errors.Is(err, cs.ErrLocked):
		return gen.NewApplicationError(gen.PlumbCodeForbidden, "error.settings.locked",
			"this setting is set by your organisation or by how Plumb was started", false, nil)
	case errors.Is(err, cs.ErrInvalid):
		return &gen.RPCError{
			Code: int64(gen.ErrorCodeInvalidParams), Message: err.Error(),
			Data: &gen.ErrorData{PlumbCode: gen.PlumbCodeInvalidParams, MessageKey: "error.settings.invalid", Details: map[string]string{"path": "changes"}},
		}
	}
	return err
}

func meta(revision string, now time.Time) gen.ResultMeta {
	return gen.ResultMeta{SnapshotID: "settings@" + revision, IndexedAt: now.UTC()}
}
