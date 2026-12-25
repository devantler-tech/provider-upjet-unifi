// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

// Package trafficroute reconciles TrafficRoutes.
package trafficroute

import (
	"context"
	"encoding/json"
	"net/netip"
	"slices"
	"strings"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/devantler-tech/provider-unifi/apis/v1alpha1"
	"github.com/devantler-tech/provider-unifi/internal/clients/unifi"
	"github.com/devantler-tech/provider-unifi/internal/controller/reconciler"
)

const (
	errNetworks = "cannot read the networks"
	errNetwork  = "the site has %d networks named %q, and the route needs exactly one"
	errAddress  = "%q is not an IP address or a subnet"

	fieldAddresses = "ip_addresses"
	fieldDomains   = "domains"
)

// SetupGated adds the TrafficRoute controller once its CRD is established.
func SetupGated(mgr ctrl.Manager, o controller.Options, s unifi.Settings) error {
	return reconciler.SetupAPI(mgr, o, s, reconciler.Kind{
		GroupKind: v1alpha1.TrafficRouteGroupKind,
		GVK:       v1alpha1.TrafficRouteGroupVersionKind,
		Object:    &v1alpha1.TrafficRoute{},
		List:      &v1alpha1.TrafficRouteList{},
	}, API)
}

// API maps a TrafficRoute to a policy-based route.
var API = reconciler.API[*v1alpha1.TrafficRoute]{
	Collection: (*unifi.Client).TrafficRoutes,
	Is: func(cr *v1alpha1.TrafficRoute, o unifi.Object) bool {
		description, _ := unifi.Value[string](o, "description")
		return description == cr.Spec.ForProvider.Description
	},
	Fields: fields,
	Defaults: unifi.Fields{
		"enabled":             true,
		"kill_switch_enabled": false,
		"target_devices":      []map[string]string{{"type": "ALL_CLIENTS"}},
	},
	Show: func(cr *v1alpha1.TrafficRoute, o unifi.Object) {
		cr.Status.AtProvider.Enabled, _ = unifi.Value[bool](o, "enabled")
	},
}

func fields(ctx context.Context, in reconciler.Input[*v1alpha1.TrafficRoute], live unifi.Object) (unifi.Fields, error) {
	p := in.CR.Spec.ForProvider
	network, err := networkID(ctx, in.Client, p.NetworkName)
	if err != nil {
		return nil, err
	}
	addresses, err := addressEntries(p.Addresses)
	if err != nil {
		return nil, err
	}
	domains := make([]unifi.Fields, 0, len(p.Domains))
	for _, d := range p.Domains {
		domains = append(domains, unifi.Fields{"domain": d})
	}
	f := unifi.Fields{"network_id": network, "matching_target": "IP"}
	if len(domains) > 0 {
		f["matching_target"] = "DOMAIN"
	}
	if live == nil {
		f["description"] = p.Description
	}
	if !holds(live, fieldAddresses, "ip_or_subnet", p.Addresses) {
		f[fieldAddresses] = addresses
	}
	if !holds(live, fieldDomains, "domain", p.Domains) {
		f[fieldDomains] = domains
	}
	if p.Enabled != nil {
		f["enabled"] = *p.Enabled
	}
	return f, nil
}

// addressEntries returns the entries of a new list of addresses.
func addressEntries(addresses []string) ([]unifi.Fields, error) {
	out := make([]unifi.Fields, 0, len(addresses))
	for _, a := range addresses {
		version, err := ipVersion(a)
		if err != nil {
			return nil, err
		}
		out = append(out, unifi.Fields{"ip_or_subnet": a, "ip_version": version})
	}
	return out, nil
}

// holds reports whether the entries of a list of the route name exactly the
// wanted destinations, in any order. An entry holds more than its name, such
// as ports, which the comparison leaves alone.
func holds(live unifi.Object, list, name string, want []string) bool {
	if live == nil {
		return false
	}
	entries, _ := unifi.Value[[]map[string]json.RawMessage](live, list)
	got := make([]string, 0, len(entries))
	for _, entry := range entries {
		v, _ := unifi.Value[string](unifi.Object(entry), name)
		got = append(got, strings.ToLower(v))
	}
	wanted := make([]string, 0, len(want))
	for _, v := range want {
		wanted = append(wanted, strings.ToLower(v))
	}
	slices.Sort(got)
	slices.Sort(wanted)
	return slices.Equal(got, wanted)
}

func ipVersion(a string) (string, error) {
	addr, err := netip.ParseAddr(a)
	if err != nil {
		prefix, err := netip.ParsePrefix(a)
		if err != nil {
			return "", errors.Errorf(errAddress, a)
		}
		addr = prefix.Addr()
	}
	if addr.Is4() {
		return "v4", nil
	}
	return "v6", nil
}

// networkID returns the ID of the site's one network with a name.
func networkID(ctx context.Context, c *unifi.Client, name string) (string, error) {
	all, err := c.Networks().List(ctx)
	if err != nil {
		return "", errors.Wrap(err, errNetworks)
	}
	var ids []string
	for _, o := range all {
		if v, _ := unifi.Value[string](o, "name"); v == name {
			ids = append(ids, o.ID())
		}
	}
	if len(ids) != 1 || ids[0] == "" {
		return "", errors.Errorf(errNetwork, len(ids), name)
	}
	return ids[0], nil
}
