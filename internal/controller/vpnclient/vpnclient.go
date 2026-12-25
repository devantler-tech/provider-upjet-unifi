// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

// Package vpnclient reconciles VPNClients.
package vpnclient

import (
	"context"
	"encoding/base64"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/devantler-tech/provider-unifi/apis/v1alpha1"
	"github.com/devantler-tech/provider-unifi/internal/clients/unifi"
	"github.com/devantler-tech/provider-unifi/internal/controller/reconciler"
)

const (
	errKey = "the value of the key %q of the Secret %q is not a WireGuard key"

	purpose = "vpn-client"
	vpnType = "wireguard-client"

	// keyBytes is the size of a WireGuard key.
	keyBytes = 32
)

// SetupGated adds the VPNClient controller once its CRD is established.
func SetupGated(mgr ctrl.Manager, o controller.Options, s unifi.Settings) error {
	return reconciler.SetupAPI(mgr, o, s, reconciler.Kind{
		GroupKind: v1alpha1.VPNClientGroupKind,
		GVK:       v1alpha1.VPNClientGroupVersionKind,
		Object:    &v1alpha1.VPNClient{},
		List:      &v1alpha1.VPNClientList{},
	}, API)
}

// API maps a VPNClient to a network that is a WireGuard VPN client.
var API = reconciler.API[*v1alpha1.VPNClient]{
	Collection: (*unifi.Client).Networks,
	Is: func(cr *v1alpha1.VPNClient, o unifi.Object) bool {
		name, _ := unifi.Value[string](o, "name")
		p, _ := unifi.Value[string](o, "purpose")
		t, _ := unifi.Value[string](o, "vpn_type")
		return name == cr.Spec.ForProvider.Name && p == purpose && t == vpnType
	},
	Fields: fields,
	Defaults: unifi.Fields{
		"enabled":                                true,
		"purpose":                                purpose,
		"vpn_client_default_route":               false,
		"vpn_client_pull_dns":                    false,
		"wireguard_interface":                    "wan",
		"wireguard_client_peer_port":             51820,
		"wireguard_client_preshared_key_enabled": false,
	},
	Show: func(cr *v1alpha1.VPNClient, o unifi.Object) {
		cr.Status.AtProvider.Enabled, _ = unifi.Value[bool](o, "enabled")
	},
}

func fields(ctx context.Context, in reconciler.Input[*v1alpha1.VPNClient], live unifi.Object) (unifi.Fields, error) {
	p := in.CR.Spec.ForProvider
	private, err := key(ctx, in, p.WireGuard.PrivateKeySecretRef)
	if err != nil {
		return nil, err
	}
	var public string
	if ref := p.WireGuard.Peer.PublicKeySecretRef; ref != nil {
		if public, err = key(ctx, in, *ref); err != nil {
			return nil, err
		}
	} else if p.WireGuard.Peer.PublicKey != nil {
		public = *p.WireGuard.Peer.PublicKey
	}
	f := unifi.Fields{
		"ip_subnet":                        p.Subnet,
		"wireguard_client_mode":            "manual",
		"wireguard_client_peer_ip":         p.WireGuard.Peer.IP,
		"wireguard_client_peer_public_key": public,
		"x_wireguard_private_key":          private,
	}
	set(f, "vpn_client_default_route", p.DefaultRoute)
	set(f, "vpn_client_pull_dns", p.PullDNS)
	set(f, "wireguard_interface", p.WireGuard.Interface)
	set(f, "wireguard_client_peer_port", p.WireGuard.Peer.Port)
	if live == nil {
		f["name"], f["vpn_type"] = p.Name, vpnType
	}
	if servers := p.WireGuard.DNSServers; len(servers) > 0 {
		f["dhcpd_dns_1"], f["dhcpd_dns_2"] = servers[0], ""
		if len(servers) > 1 {
			f["dhcpd_dns_2"] = servers[1]
		}
	}
	return f, nil
}

// set adds a field that the spec sets. One that it leaves out is not managed.
func set[T any](f unifi.Fields, name string, v *T) {
	if v != nil {
		f[name] = *v
	}
}

// key returns a WireGuard key from a Secret of the VPNClient's namespace.
func key(ctx context.Context, in reconciler.Input[*v1alpha1.VPNClient], ref v1alpha1.SecretKeyRef) (string, error) {
	v, err := reconciler.SecretValue(ctx, in.Kube, in.CR.GetNamespace(), ref.Name, ref.Key)
	if err != nil {
		return "", err
	}
	if b, err := base64.StdEncoding.DecodeString(v); err != nil || len(b) != keyBytes {
		return "", errors.Errorf(errKey, ref.Key, ref.Name)
	}
	return v, nil
}
