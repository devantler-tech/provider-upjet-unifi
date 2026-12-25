// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

// Package dnsrecord reconciles DNSRecords.
package dnsrecord

import (
	"context"
	"strings"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/devantler-tech/provider-unifi/apis/v1alpha1"
	"github.com/devantler-tech/provider-unifi/internal/clients/unifi"
	"github.com/devantler-tech/provider-unifi/internal/controller/reconciler"
)

// SetupGated adds the DNSRecord controller once its CRD is established.
func SetupGated(mgr ctrl.Manager, o controller.Options, s unifi.Settings) error {
	return reconciler.SetupAPI(mgr, o, s, reconciler.Kind{
		GroupKind: v1alpha1.DNSRecordGroupKind,
		GVK:       v1alpha1.DNSRecordGroupVersionKind,
		Object:    &v1alpha1.DNSRecord{},
		List:      &v1alpha1.DNSRecordList{},
	}, API)
}

// API maps a DNSRecord to a static DNS record.
var API = reconciler.API[*v1alpha1.DNSRecord]{
	Collection: (*unifi.Client).DNSRecords,
	Is: func(cr *v1alpha1.DNSRecord, o unifi.Object) bool {
		name, _ := unifi.Value[string](o, "key")
		kind, _ := unifi.Value[string](o, "record_type")
		return strings.EqualFold(name, cr.Spec.ForProvider.Name) && kind == cr.Spec.ForProvider.Type
	},
	// A name can have several values, so a record with another value can be
	// someone else's.
	Adoptable: func(cr *v1alpha1.DNSRecord, o unifi.Object) bool {
		value, _ := unifi.Value[string](o, "value")
		return value == cr.Spec.ForProvider.Value
	},
	Fields: func(_ context.Context, in reconciler.Input[*v1alpha1.DNSRecord], live unifi.Object) (unifi.Fields, error) {
		p := in.CR.Spec.ForProvider
		f := unifi.Fields{"value": p.Value}
		if live == nil {
			f["key"], f["record_type"] = p.Name, p.Type
		}
		if p.Enabled != nil {
			f["enabled"] = *p.Enabled
		}
		return f, nil
	},
	Defaults: unifi.Fields{"enabled": true},
	Show: func(cr *v1alpha1.DNSRecord, o unifi.Object) {
		s := &cr.Status.AtProvider
		s.Value, _ = unifi.Value[string](o, "value")
		s.Enabled, _ = unifi.Value[bool](o, "enabled")
	},
}
