// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package unifi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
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

// secretPrefix starts the name of a field that holds a secret.
const secretPrefix = "x_"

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
	out := make(Object, len(o)+len(fields))
	maps.Copy(out, o)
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

// Differs returns the names of the fields whose value the object does not
// have. A field the controller leaves out has its zero value, except a
// secret, whose name starts with x_: when the controller does not show it,
// nothing says that it differs.
func (o Object) Differs(fields Fields) ([]string, error) {
	var out []string
	for name, v := range fields {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("cannot encode the field %s", name)
		}
		want, live := decode(b), decode(o[name])
		if live == nil && strings.HasPrefix(name, secretPrefix) {
			continue
		}
		if !same(want, live) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out, nil
}

// Hidden returns the names of the fields that hold a secret and that the
// controller left out of its answer. An update replaces the whole object, so it
// has to send them again.
func (o Object) Hidden(fields Fields) []string {
	var out []string
	for name := range fields {
		if strings.HasPrefix(name, secretPrefix) && decode(o[name]) == nil {
			out = append(out, name)
		}
	}
	return out
}

// Only returns the fields with the given names.
func (f Fields) Only(names []string) Fields {
	out := Fields{}
	for _, name := range names {
		out[name] = f[name]
	}
	return out
}

func decode(b []byte) any {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return nil
	}
	return v
}

// same compares two decoded values. The controller sends some numbers as
// strings.
func same(want, live any) bool {
	if live == nil {
		switch w := want.(type) {
		case nil:
			return true
		case bool:
			return !w
		case string:
			return w == ""
		case []any:
			return len(w) == 0
		}
		return false
	}
	if n, ok := want.(json.Number); ok {
		return fmt.Sprint(live) == n.String()
	}
	return reflect.DeepEqual(want, live)
}
