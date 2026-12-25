// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package apis_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"k8s.io/apiextensions-apiserver/pkg/apis/apiextensions"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	structuralschema "k8s.io/apiextensions-apiserver/pkg/apiserver/schema"
	"k8s.io/apiextensions-apiserver/pkg/apiserver/schema/cel"
	"k8s.io/apiextensions-apiserver/pkg/apiserver/schema/defaulting"
	"k8s.io/apiextensions-apiserver/pkg/apiserver/schema/listtype"
	"k8s.io/apiextensions-apiserver/pkg/apiserver/schema/pruning"
	"k8s.io/apiextensions-apiserver/pkg/apiserver/validation"
	utiljson "k8s.io/apimachinery/pkg/util/json"
	"k8s.io/apimachinery/pkg/util/validation/field"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	celconfig "k8s.io/apiserver/pkg/apis/cel"
	"sigs.k8s.io/yaml"
)

const (
	group = "unifi.m.crossplane.io"
)

// A crd validates objects of one kind as the API server does on create:
// defaulting, pruning of unknown fields, OpenAPI schema validation and the
// CEL rules (x-kubernetes-validations).
type crd struct {
	structural *structuralschema.Structural
	schema     validation.SchemaValidator
	cel        *cel.Validator
}

// loadCRDs reads the generated CRDs, keyed by apiVersion and kind.
func loadCRDs(t *testing.T) map[string]*crd {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "package", "crds", "*.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no CRDs found under package/crds: %v", err)
	}
	out := map[string]*crd{}
	for _, f := range files {
		data, err := os.ReadFile(f) //nolint:gosec // Test fixture paths from the repository.
		if err != nil {
			t.Fatal(err)
		}
		def := &apiextensionsv1.CustomResourceDefinition{}
		if err := yaml.UnmarshalStrict(data, def); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, v := range def.Spec.Versions {
			internal := &apiextensions.JSONSchemaProps{}
			if err := apiextensionsv1.Convert_v1_JSONSchemaProps_To_apiextensions_JSONSchemaProps(v.Schema.OpenAPIV3Schema, internal, nil); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			s, err := structuralschema.NewStructural(internal)
			if err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			sv, _, err := validation.NewSchemaValidator(internal)
			if err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			out[def.Spec.Group+"/"+v.Name+"/"+def.Spec.Names.Kind] = &crd{
				structural: s,
				schema:     sv,
				cel:        cel.NewValidator(s, true, celconfig.PerCallLimit),
			}
		}
	}
	return out
}

// validate returns every reason the API server would reject obj on create.
// obj must hold integers as int64, as the API server decodes them: see
// decode.
func (c *crd) validate(obj map[string]any) field.ErrorList {
	return c.validateUpdate(obj, nil)
}

// validateUpdate returns every reason the API server would reject obj, as
// an update of old when old is not nil, so that transition rules apply.
func (c *crd) validateUpdate(obj, old map[string]any) field.ErrorList {
	defaulting.Default(obj, c.structural)
	var errs field.ErrorList
	opts := structuralschema.UnknownFieldPathOptions{TrackUnknownFieldPaths: true}
	for _, p := range pruning.PruneWithOptions(obj, c.structural, true, opts) {
		errs = append(errs, field.Invalid(field.NewPath(p), nil, "unknown field"))
	}
	errs = append(errs, validation.ValidateCustomResource(nil, obj, c.schema)...)
	errs = append(errs, listtype.ValidateListSetsAndMaps(nil, c.structural, obj)...)
	var oldObj any
	if old != nil {
		defaulting.Default(old, c.structural)
		oldObj = old
	}
	celErrs, _ := c.cel.Validate(context.Background(), nil, c.structural, obj, oldObj, celconfig.RuntimeCELCostBudget)
	return append(errs, celErrs...)
}

// documents returns every YAML document of a file.
func documents(t *testing.T, path string) []map[string]any {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // Test fixture paths from the repository.
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // Read-only file.
	var out []map[string]any
	dec := utilyaml.NewYAMLOrJSONDecoder(f, 4096)
	for {
		var raw json.RawMessage
		err := dec.Decode(&raw)
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		doc := decode(t, raw)
		if len(doc) > 0 {
			out = append(out, doc)
		}
	}
}

// decode decodes a JSON object as the API server does: integers become
// int64, which the CEL rules on integer fields need, not float64.
func decode(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	obj := map[string]any{}
	if string(raw) == "null" {
		return obj
	}
	if err := utiljson.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	return obj
}

func key(obj map[string]any) string {
	apiVersion, _ := obj["apiVersion"].(string)
	kind, _ := obj["kind"].(string)
	return apiVersion + "/" + kind
}

// TestExamples validates every manifest of this provider's API group under
// examples/ against the generated CRDs, and requires an example of each kind.
func TestExamples(t *testing.T) {
	crds := loadCRDs(t)
	seen := map[string]bool{}
	err := filepath.WalkDir(filepath.Join("..", "examples"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return err
		}
		for _, doc := range documents(t, path) {
			if !strings.HasPrefix(key(doc), group+"/") {
				continue
			}
			c, ok := crds[key(doc)]
			if !ok {
				t.Errorf("%s: no CRD for %s", path, key(doc))
				continue
			}
			for _, e := range c.validate(doc) {
				t.Errorf("%s: %s", path, e)
			}
			seen[key(doc)] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for k := range crds {
		if !strings.HasSuffix(k, "/ProviderConfigUsage") && !seen[k] {
			t.Errorf("no example of %s under examples/", k)
		}
	}
}

// example returns the first example of a kind.
func example(t *testing.T, file string) map[string]any {
	t.Helper()
	return documents(t, filepath.Join("..", "examples", file))[0]
}

// set changes a field below spec.forProvider, or removes it when v is nil.
func set(obj map[string]any, path string, v any) {
	fields := append([]string{"spec", "forProvider"}, strings.Split(path, ".")...)
	for _, f := range fields[:len(fields)-1] {
		obj, _ = obj[f].(map[string]any)
	}
	if last := fields[len(fields)-1]; v == nil {
		delete(obj, last)
	} else {
		obj[last] = v
	}
}

func TestRules(t *testing.T) {
	t.Parallel()
	const (
		dns, route, vpn = "dnsrecord.yaml", "trafficroute.yaml", "vpnclient.yaml"
		secretRef       = "wireguard.peer.publicKeySecretRef"
	)
	crds := loadCRDs(t)
	ref := map[string]any{"name": "a", "key": "b"}
	for name, tc := range map[string]struct {
		file    string
		change  map[string]any
		refused bool
	}{
		"record as is":              {file: dns},
		"wildcard name":             {file: dns, change: map[string]any{"name": "*.example.com"}},
		"unknown type":              {file: dns, change: map[string]any{"type": "MX"}, refused: true},
		"no value":                  {file: dns, change: map[string]any{"value": nil}, refused: true},
		"domains":                   {file: route, change: map[string]any{"addresses": nil, "domains": []any{"example.com"}}},
		"addresses and domains":     {file: route, change: map[string]any{"domains": []any{"example.com"}}, refused: true},
		"no destination":            {file: route, change: map[string]any{"addresses": nil}, refused: true},
		"empty destination":         {file: route, change: map[string]any{"addresses": []any{}}, refused: true},
		"address is a name":         {file: route, change: map[string]any{"addresses": []any{"example.com"}}, refused: true},
		"public key from a Secret":  {file: vpn, change: map[string]any{"wireguard.peer.publicKey": nil, secretRef: ref}},
		"two public keys":           {file: vpn, change: map[string]any{secretRef: ref}, refused: true},
		"no public key":             {file: vpn, change: map[string]any{"wireguard.peer.publicKey": nil}, refused: true},
		"public key is no key":      {file: vpn, change: map[string]any{"wireguard.peer.publicKey": "abc"}, refused: true},
		"three DNS servers":         {file: vpn, change: map[string]any{"wireguard.dnsServers": []any{"192.0.2.1", "192.0.2.2", "192.0.2.3"}}, refused: true},
		"interface is not a WAN":    {file: vpn, change: map[string]any{"wireguard.interface": "lan"}, refused: true},
		"a field that is not there": {file: vpn, change: map[string]any{"wireguard.privateKey": "x"}, refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			obj := example(t, tc.file)
			for path, v := range tc.change {
				set(obj, path, v)
			}
			if errs := crds[key(obj)].validate(obj); (len(errs) > 0) != tc.refused {
				t.Errorf("refused is %t, want %t: %v", len(errs) > 0, tc.refused, errs)
			}
		})
	}
}

// The provider finds an object by these fields, so a change would make it
// leave the old object behind.
func TestIdentityIsImmutable(t *testing.T) {
	t.Parallel()
	crds := loadCRDs(t)
	for _, tc := range []struct{ file, field, value string }{
		{"dnsrecord.yaml", "name", "other.example.com"},
		{"dnsrecord.yaml", "type", "AAAA"},
		{"trafficroute.yaml", "description", "other"},
		{"vpnclient.yaml", "name", "other"},
	} {
		obj := example(t, tc.file)
		set(obj, tc.field, tc.value)
		if errs := crds[key(obj)].validateUpdate(obj, example(t, tc.file)); len(errs) != 1 || !strings.Contains(errs[0].Error(), "immutable") {
			t.Errorf("%s of %s: got %v, want it refused as immutable", tc.field, tc.file, errs)
		}
	}
}
