// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package unifi

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
)

const idField = "_id"

// Fields are the managed fields of an object, by their name in the API.
type Fields map[string]any

// An Object is an object exactly as the controller sent it. It can hold
// secrets, such as a VPN client's private key, so it must never reach a log,
// a condition or an event.
type Object map[string]json.RawMessage

// ID is the object's ID, or empty.
func (o Object) ID() string {
	id, _ := Value[string](o, idField)
	return id
}

// Value returns a field, and whether the object holds it with that type.
func Value[T any](o Object, field string) (T, bool) {
	var v *T
	raw, ok := o[field]
	if !ok || json.Unmarshal(raw, &v) != nil || v == nil {
		var zero T
		return zero, false
	}
	return *v, true
}

// String hides the object's content from logs and errors.
func (o Object) String() string { return fmt.Sprintf("UniFi object with %d fields", len(o)) }

// GoString hides the object's content from logs and errors.
func (o Object) GoString() string { return o.String() }

// with returns a copy of the object with fields changed. It leaves o alone.
func (o Object) with(fields Fields) (Object, error) {
	out := maps.Clone(o)
	for name, v := range fields {
		if name == idField {
			return nil, errors.New("the ID of an object cannot be changed")
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("cannot encode the field %s", name)
		}
		out[name] = raw
	}
	return out, nil
}
