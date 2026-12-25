// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package controller_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/devantler-tech/provider-unifi/apis/v1alpha1"
	"github.com/devantler-tech/provider-unifi/internal/clients/unifi"
	"github.com/devantler-tech/provider-unifi/internal/clients/unifi/unifitest"
	"github.com/devantler-tech/provider-unifi/internal/controller/dnsrecord"
	"github.com/devantler-tech/provider-unifi/internal/controller/reconciler"
	"github.com/devantler-tech/provider-unifi/internal/controller/trafficroute"
	"github.com/devantler-tech/provider-unifi/internal/controller/vpnclient"
)

const (
	namespace    = "unifi"
	clusterName  = "cluster"
	nameField    = "name"
	enabledField = "enabled"
	purposeField = "purpose"
	subnet       = "192.0.2.0/24"
	privateKey   = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAE="
	publicKey    = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAI="
)

// step runs what one reconcile does, with a new external client.
type step[T resource.ModernManaged] struct {
	t    *testing.T
	srv  *unifitest.Server
	api  reconciler.API[T]
	kube client.Client
}

func steps[T resource.ModernManaged](t *testing.T, api reconciler.API[T], objs ...client.Object) step[T] {
	t.Helper()
	return step[T]{t, unifitest.New(t), api, fake.NewClientBuilder().WithObjects(objs...).Build()}
}

func (s step[T]) external() managed.TypedExternalClient[T] {
	s.t.Helper()
	c, err := unifi.New(s.srv.Cloud(), unifitest.Site, unifitest.Key)
	if err != nil {
		s.t.Fatal(err)
	}
	return s.api.External(c, s.kube)
}

func (s step[T]) observe(cr T) (managed.ExternalObservation, error) {
	s.t.Helper()
	return s.external().Observe(context.Background(), cr)
}

// reconcile observes and then creates or updates, and returns the diff.
func (s step[T]) reconcile(cr T) string {
	s.t.Helper()
	ctx, e := context.Background(), s.external()
	o, err := e.Observe(ctx, cr)
	switch {
	case err != nil:
	case !o.ResourceExists:
		_, err = e.Create(ctx, cr)
	case !o.ResourceUpToDate:
		_, err = e.Update(ctx, cr)
	}
	if err != nil {
		s.t.Fatal(err)
	}
	return o.Diff
}

// settled fails unless a reconcile finds nothing to change.
func (s step[T]) settled(cr T) {
	s.t.Helper()
	o, err := s.observe(cr)
	if err != nil || !o.ResourceExists || !o.ResourceUpToDate {
		s.t.Fatalf("not settled: %+v, %v", o, err)
	}
}

func (s step[T]) remove(cr T) {
	s.t.Helper()
	cr.SetDeletionTimestamp(ptr.To(metav1.Now()))
	e := s.external()
	o, err := e.Observe(context.Background(), cr)
	if err != nil {
		s.t.Fatal(err)
	}
	if o.ResourceExists {
		if _, err := e.Delete(context.Background(), cr); err != nil {
			s.t.Fatal(err)
		}
	}
}

func network() unifitest.Object { return unifitest.Object{nameField: "vpn"} }

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func record(value string) *v1alpha1.DNSRecord {
	cr := &v1alpha1.DNSRecord{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: "nas"}}
	cr.Spec.ForProvider = v1alpha1.DNSRecordParameters{Name: "nas.example.com", Type: "A", Value: value}
	return cr
}

func liveRecord(value string) unifitest.Object {
	return unifitest.Object{"key": "nas.example.com", "record_type": "A", "value": value, enabledField: false, "ttl": 300}
}

func TestDNSRecordLifecycle(t *testing.T) {
	t.Parallel()
	s := steps(t, dnsrecord.API)
	cr := record("192.0.2.1")
	s.reconcile(cr)
	s.settled(cr)
	if got := s.srv.Objects(unifitest.DNS)[0]; got[enabledField] != true || got["key"] != "nas.example.com" || got["record_type"] != "A" {
		t.Errorf("created %v", got)
	}
	cr.Spec.ForProvider.Value = "192.0.2.2"
	if diff := s.reconcile(cr); diff != "value" {
		t.Errorf("diff %q, want value", diff)
	}
	s.settled(cr)
	s.remove(cr)
	if n := len(s.srv.Objects(unifitest.DNS)); n != 0 {
		t.Errorf("%d records left", n)
	}
}

func TestDNSRecordAdoptsTheSameValueAndLeavesTheRestAlone(t *testing.T) {
	t.Parallel()
	s := steps(t, dnsrecord.API)
	id := s.srv.Add(unifitest.DNS, liveRecord("192.0.2.1"))
	s.srv.Add(unifitest.DNS, liveRecord("192.0.2.9"))
	cr := record("192.0.2.1")
	o, err := s.observe(cr)
	if err != nil || !o.ResourceUpToDate || !o.ResourceLateInitialized || meta.GetExternalName(cr) != id {
		t.Fatalf("got %+v, %v, external name %q", o, err, meta.GetExternalName(cr))
	}
	cr.Spec.ForProvider.Value = "192.0.2.3"
	s.reconcile(cr)
	got := s.srv.Objects(unifitest.DNS)[0]
	if got["value"] != "192.0.2.3" || got["ttl"] != float64(300) || got[enabledField] != false {
		t.Errorf("the update changed more than the value: %v", got)
	}
}

func TestDNSRecordNeverTakesAnotherRecord(t *testing.T) {
	t.Parallel()
	s := steps(t, dnsrecord.API)
	id := s.srv.Add(unifitest.DNS, liveRecord("192.0.2.9"))
	other := s.srv.Add(unifitest.DNS, unifitest.Object{"key": "x.example.com", "record_type": "A", "value": "192.0.2.1"})

	if _, err := s.observe(record("192.0.2.1")); err == nil {
		t.Error("a record with another value must not be taken or duplicated")
	}
	wrong := record("192.0.2.1")
	meta.SetExternalName(wrong, other)
	if _, err := s.observe(wrong); err == nil {
		t.Error("an external name of another record must be refused")
	}
	s.remove(record("192.0.2.1"))
	if w := s.srv.Writes(); len(w) != 0 {
		t.Fatalf("wrote %v", w)
	}
	chosen := record("192.0.2.1")
	meta.SetExternalName(chosen, id)
	s.reconcile(chosen)
	s.settled(chosen)
}

func TestDeletingAGoneRecordLeavesItsTwin(t *testing.T) {
	t.Parallel()
	s := steps(t, dnsrecord.API)
	s.srv.Add(unifitest.DNS, liveRecord("192.0.2.1"))
	cr := record("192.0.2.1")
	meta.SetExternalName(cr, "gone")
	s.remove(cr)
	if n := len(s.srv.Objects(unifitest.DNS)); n != 1 {
		t.Errorf("%d records left, want 1", n)
	}
}

func route() *v1alpha1.TrafficRoute {
	cr := &v1alpha1.TrafficRoute{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: clusterName}}
	cr.Spec.ForProvider = v1alpha1.TrafficRouteParameters{
		Description: "Cluster", NetworkName: "vpn", Addresses: []string{subnet, "2001:db8::1"},
	}
	return cr
}

func TestTrafficRouteLifecycle(t *testing.T) {
	t.Parallel()
	s := steps(t, trafficroute.API)
	cr := route()
	if _, err := s.external().Create(context.Background(), cr); err == nil {
		t.Error("a route to a missing network must not be created")
	}
	id := s.srv.Add(unifitest.Networks, network())
	s.reconcile(cr)
	s.settled(cr)
	got := asJSON(t, s.srv.Objects(unifitest.Routes)[0])
	want := `{"_id":"id2","description":"Cluster","domains":[],"enabled":true,` +
		`"ip_addresses":[{"ip_or_subnet":"192.0.2.0/24","ip_version":"v4"},{"ip_or_subnet":"2001:db8::1","ip_version":"v6"}],` +
		`"kill_switch_enabled":false,"matching_target":"IP","network_id":"` + id + `","target_devices":[{"type":"ALL_CLIENTS"}]}`
	if got != want {
		t.Errorf("created %s\nwant    %s", got, want)
	}

	cr.Spec.ForProvider.Addresses = []string{"2001:DB8::1", subnet}
	s.settled(cr)
	cr.Spec.ForProvider.Addresses, cr.Spec.ForProvider.Domains = nil, []string{"example.com"}
	if diff := s.reconcile(cr); diff != "domains, ip_addresses, matching_target" {
		t.Errorf("diff %q", diff)
	}
	s.settled(cr)
	cr.Spec.ForProvider.Enabled = ptr.To(false)
	if diff := s.reconcile(cr); diff != "enabled" {
		t.Errorf("diff %q, want enabled", diff)
	}

	s.srv.Add(unifitest.Networks, network())
	if _, err := s.observe(cr); err == nil {
		t.Error("two networks with the name must be an error")
	}
	s.remove(cr)
	if n := len(s.srv.Objects(unifitest.Routes)); n != 0 {
		t.Errorf("%d routes left: deleting must not need the network", n)
	}
}

func TestTrafficRouteRefusesABadAddressAndAnAmbiguousName(t *testing.T) {
	t.Parallel()
	s := steps(t, trafficroute.API)
	s.srv.Add(unifitest.Networks, network())
	bad := route()
	bad.Spec.ForProvider.Addresses = []string{"999.1.1.1"}
	if _, err := s.external().Create(context.Background(), bad); err == nil {
		t.Error("a bad address must be refused")
	}
	s.srv.Add(unifitest.Routes, unifitest.Object{"description": "Cluster"})
	s.srv.Add(unifitest.Routes, unifitest.Object{"description": "Cluster"})
	if _, err := s.observe(route()); err == nil {
		t.Error("two routes with the description must be an error")
	}
	if w := s.srv.Writes(); len(w) != 0 {
		t.Errorf("wrote %v", w)
	}
}

func vpn() *v1alpha1.VPNClient {
	cr := &v1alpha1.VPNClient{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: clusterName}}
	cr.Spec.ForProvider = v1alpha1.VPNClientParameters{
		Name: clusterName, Subnet: "192.0.2.2/32",
		WireGuard: v1alpha1.WireGuardParameters{
			DNSServers:          []string{"192.0.2.53"},
			PrivateKeySecretRef: v1alpha1.SecretKeyRef{Name: "wg", Key: "private"},
			Peer: v1alpha1.WireGuardPeer{
				IP:                 "198.51.100.1",
				PublicKeySecretRef: &v1alpha1.SecretKeyRef{Name: "wg", Key: "public"},
			},
		},
	}
	return cr
}

func keys(ns, private string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "wg"},
		Data:       map[string][]byte{"private": []byte(private), "public": []byte(publicKey)},
	}
}

func TestVPNClientLifecycle(t *testing.T) {
	t.Parallel()
	s := steps(t, vpnclient.API, keys(namespace, privateKey+"\n"))
	// A network with the same name that is not a VPN client.
	s.srv.Add(unifitest.Networks, unifitest.Object{nameField: clusterName, purposeField: "corporate"})
	cr := vpn()
	s.reconcile(cr)
	s.settled(cr)
	got := s.srv.Objects(unifitest.Networks)[1]
	for field, want := range (unifitest.Object{
		nameField: clusterName, purposeField: "vpn-client", "vpn_type": "wireguard-client", enabledField: true,
		"x_wireguard_private_key": privateKey, "wireguard_client_peer_public_key": publicKey,
		"wireguard_client_peer_port": float64(51820), "dhcpd_dns_1": "192.0.2.53",
	}) {
		if got[field] != want {
			t.Errorf("%s is %v, want %v", field, got[field], want)
		}
	}

	if err := s.kube.Update(context.Background(), keys(namespace, publicKey)); err != nil {
		t.Fatal(err)
	}
	if diff := s.reconcile(cr); diff != "x_wireguard_private_key" {
		t.Errorf("diff %q after a new private key", diff)
	}
	s.settled(cr)
	shown := asJSON(t, cr)
	if strings.Contains(shown, privateKey) || strings.Contains(shown, publicKey) {
		t.Errorf("the resource shows a key: %s", shown)
	}
	s.remove(cr)
	if n := len(s.srv.Objects(unifitest.Networks)); n != 1 {
		t.Errorf("%d networks left, want the unrelated one", n)
	}
}

// TestObservingNeedsOnlyTheName proves that a VPNClient that may not update
// is observed without its keys: nothing would use a comparison with them.
func TestObservingNeedsOnlyTheName(t *testing.T) {
	t.Parallel()
	s := steps(t, vpnclient.API)
	s.srv.Add(unifitest.Networks, unifitest.Object{nameField: clusterName, purposeField: "vpn-client", "vpn_type": "wireguard-client", enabledField: true})
	cr := vpn()
	if _, err := s.observe(cr); err == nil {
		t.Error("Observe without the key's Secret succeeded, want an error: the provider may update the VPN")
	}

	cr = vpn()
	cr.SetManagementPolicies(xpv2.ManagementPolicies{xpv2.ManagementActionObserve})
	got, err := s.observe(cr)
	if err != nil || !got.ResourceExists || !got.ResourceUpToDate {
		t.Errorf("Observe = %+v, %v, want an existing object and no error", got, err)
	}
	if !cr.Status.AtProvider.Enabled {
		t.Error("the status does not show the VPN")
	}
}

func TestVPNClientReadsOnlyValidKeysOfItsNamespace(t *testing.T) {
	t.Parallel()
	const bad = "not-a-key"
	for name, secret := range map[string]*corev1.Secret{
		"another namespace": keys("other", privateKey),
		"not a key":         keys(namespace, bad),
		"empty":             keys(namespace, " \n"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := steps(t, vpnclient.API, secret)
			_, err := s.external().Create(context.Background(), vpn())
			if err == nil || strings.Contains(err.Error(), bad) {
				t.Errorf("got %v, want an error without the value", err)
			}
			if w := s.srv.Writes(); len(w) != 0 {
				t.Errorf("wrote %v", w)
			}
		})
	}
}

// TestVPNClientAdoptionKeepsWhatTheSpecLeavesOut proves that adopting a VPN
// does not reset settings nobody asked for. Turning off the default route of
// a VPN that carries the site's traffic would send it out unprotected.
func TestVPNClientAdoptionKeepsWhatTheSpecLeavesOut(t *testing.T) {
	t.Parallel()
	s := steps(t, vpnclient.API, keys(namespace, privateKey))
	s.srv.Add(unifitest.Networks, unifitest.Object{
		nameField: clusterName, purposeField: "vpn-client", "vpn_type": "wireguard-client", enabledField: true,
		"ip_subnet": "192.0.2.2/32", "vpn_client_default_route": true, "vpn_client_pull_dns": true,
		"wireguard_client_mode": "manual", "wireguard_interface": "wan2", "wireguard_client_peer_ip": "198.51.100.1",
		"wireguard_client_peer_port": 51999, "wireguard_client_peer_public_key": publicKey, "x_wireguard_private_key": privateKey,
	})
	cr := vpn()
	cr.Spec.ForProvider.WireGuard.DNSServers = nil
	s.settled(cr)

	cr.Spec.ForProvider.DefaultRoute = ptr.To(false)
	if diff := s.reconcile(cr); diff != "vpn_client_default_route" {
		t.Errorf("diff %q, want only the default route that the spec now sets", diff)
	}
	s.settled(cr)
}

// TestTrafficRouteKeepsThePortsOfItsAddresses proves that changing the list
// of addresses leaves the entries that stay as they are. An entry without its
// ports would route all traffic of the address.
func TestTrafficRouteKeepsThePortsOfItsAddresses(t *testing.T) {
	t.Parallel()
	s := steps(t, trafficroute.API)
	s.srv.Add(unifitest.Networks, network())
	entry := func(port int) map[string]any {
		return map[string]any{"ip_or_subnet": subnet, "ip_version": "v4", "ports": []int{port}}
	}
	cr := route()
	cr.Spec.ForProvider.Addresses = []string{subnet}
	s.srv.Add(unifitest.Routes, unifitest.Object{
		"description": cr.Spec.ForProvider.Description, enabledField: true, "matching_target": "IP",
		"network_id": s.srv.Objects(unifitest.Networks)[0]["_id"], "ip_addresses": []any{entry(443), entry(8443)}, "domains": []any{},
	})
	s.settled(cr)

	cr.Spec.ForProvider.Addresses = []string{"203.0.113.0/24", subnet}
	s.reconcile(cr)
	s.settled(cr)
	got := asJSON(t, s.srv.Objects(unifitest.Routes)[0]["ip_addresses"])
	for _, want := range []string{"[443]", "[8443]", "203.0.113.0/24"} {
		if !strings.Contains(got, want) {
			t.Errorf("addresses are %s, want %s in them", got, want)
		}
	}
	cr.Spec.ForProvider.Addresses = []string{"203.0.113.0/24"}
	s.reconcile(cr)
	s.settled(cr)
	if got := asJSON(t, s.srv.Objects(unifitest.Routes)[0]["ip_addresses"]); strings.Contains(got, "192.0.2.0") {
		t.Errorf("addresses are %s, want the removed one gone", got)
	}
}

// TestVPNClientUpdateSendsAKeyThatTheConsoleHides proves that an update, which
// replaces the whole object, never drops a key that the answer left out.
func TestVPNClientUpdateSendsAKeyThatTheConsoleHides(t *testing.T) {
	t.Parallel()
	s := steps(t, vpnclient.API, keys(namespace, privateKey))
	s.srv.Add(unifitest.Networks, unifitest.Object{
		nameField: clusterName, purposeField: "vpn-client", "vpn_type": "wireguard-client", "ip_subnet": "192.0.2.9/32",
	})
	cr := vpn()
	if diff := s.reconcile(cr); strings.Contains(diff, "x_wireguard_private_key") {
		t.Errorf("diff %q names a key that the console hides", diff)
	}
	if got := s.srv.Objects(unifitest.Networks)[0]["x_wireguard_private_key"]; got != privateKey {
		t.Error("the update left the private key out")
	}
}
