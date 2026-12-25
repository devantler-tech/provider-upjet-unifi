// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package reconciler

import (
	"context"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/devantler-tech/provider-unifi/apis/v1alpha1"
	"github.com/devantler-tech/provider-unifi/internal/clients/unifi"
	"github.com/devantler-tech/provider-unifi/internal/clients/unifi/unifitest"
)

const (
	mrNamespace = "unifi-admin"
	configName  = "default"
)

type managedExternal = managed.TypedExternalClient[*v1alpha1.DNSRecord]

type tracker struct{ tracked int }

func (t *tracker) Track(context.Context, resource.ModernManaged) error {
	t.tracked++
	return nil
}

func keySecret(ns, key, value string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "unifi"},
		Data:       map[string][]byte{key: []byte(value)},
	}
}

func cpc(allowed ...string) *v1alpha1.ClusterProviderConfig {
	return &v1alpha1.ClusterProviderConfig{
		ObjectMeta: metav1.ObjectMeta{Name: configName},
		Spec: v1alpha1.ClusterProviderConfigSpec{
			Site:              unifitest.Site,
			AllowedNamespaces: allowed,
			Credentials: v1alpha1.ClusterProviderCredentials{
				Source:    xpv2.CredentialsSourceSecret,
				SecretRef: v1alpha1.CredentialsSecretRef{Namespace: "crossplane-system", Name: "unifi", Key: "key"},
			},
		},
	}
}

func pc(ns string) *v1alpha1.ProviderConfig {
	return &v1alpha1.ProviderConfig{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: configName},
		Spec: v1alpha1.ProviderConfigSpec{
			Site: unifitest.Site,
			Credentials: v1alpha1.ProviderCredentials{
				Source:    xpv2.CredentialsSourceSecret,
				SecretRef: v1alpha1.LocalCredentialsSecretRef{Name: "unifi", Key: "key"},
			},
		},
	}
}

func dnsRecord(ns, kind string) *v1alpha1.DNSRecord {
	cr := &v1alpha1.DNSRecord{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "example"}}
	if kind != "" {
		cr.SetProviderConfigReference(&xpv2.ProviderConfigReference{Kind: kind, Name: configName})
	}
	return cr
}

func TestNewClient(t *testing.T) {
	notSecret := cpc(mrNamespace)
	notSecret.Spec.Credentials.Source = xpv2.CredentialsSourceEnvironment
	cases := map[string]struct {
		objs      []client.Object
		mg        *v1alpha1.DNSRecord
		wantErr   string
		wantTrack int
	}{
		"ClusterProviderConfigAllowed": {
			objs:      []client.Object{keySecret("crossplane-system", "key", unifitest.Key+"\n"), cpc("other", mrNamespace)},
			mg:        dnsRecord(mrNamespace, v1alpha1.ClusterProviderConfigKind),
			wantTrack: 1,
		},
		"ProviderConfig": {
			objs:      []client.Object{keySecret(mrNamespace, "key", unifitest.Key), pc(mrNamespace)},
			mg:        dnsRecord(mrNamespace, v1alpha1.ProviderConfigKind),
			wantTrack: 1,
		},
		"ProviderConfigOfAnotherNamespace": {
			objs:    []client.Object{keySecret("other", "key", unifitest.Key), pc("other")},
			mg:      dnsRecord(mrNamespace, v1alpha1.ProviderConfigKind),
			wantErr: "cannot get ProviderConfig",
		},
		"ProviderConfigSecretOfAnotherNamespace": {
			// The Secret is looked up beside the ProviderConfig only.
			objs:      []client.Object{keySecret("crossplane-system", "key", unifitest.Key), pc(mrNamespace)},
			mg:        dnsRecord(mrNamespace, v1alpha1.ProviderConfigKind),
			wantErr:   "cannot get the API key Secret",
			wantTrack: 1,
		},
		"NamespaceNotAllowed": {
			objs:    []client.Object{keySecret("crossplane-system", "key", unifitest.Key), cpc("other")},
			mg:      dnsRecord(mrNamespace, v1alpha1.ClusterProviderConfigKind),
			wantErr: `namespace "unifi-admin" is not in spec.allowedNamespaces of ClusterProviderConfig "default"`,
		},
		"NoNamespaceAllowed": {
			objs:    []client.Object{keySecret("crossplane-system", "key", unifitest.Key), cpc()},
			mg:      dnsRecord(mrNamespace, v1alpha1.ClusterProviderConfigKind),
			wantErr: "is not in spec.allowedNamespaces",
		},
		"NoProviderConfigRef": {
			mg:      dnsRecord(mrNamespace, ""),
			wantErr: "no providerConfigRef is set",
		},
		"OtherKind": {
			mg:      dnsRecord(mrNamespace, "SomethingElse"),
			wantErr: "providerConfigRef.kind must be ProviderConfig or ClusterProviderConfig",
		},
		"MissingClusterProviderConfig": {
			mg:      dnsRecord(mrNamespace, v1alpha1.ClusterProviderConfigKind),
			wantErr: "cannot get ClusterProviderConfig",
		},
		"NotSecret": {
			objs:    []client.Object{keySecret("crossplane-system", "key", unifitest.Key), notSecret},
			mg:      dnsRecord(mrNamespace, v1alpha1.ClusterProviderConfigKind),
			wantErr: "spec.credentials.source must be Secret",
		},
		"MissingSecret": {
			objs:      []client.Object{cpc(mrNamespace)},
			mg:        dnsRecord(mrNamespace, v1alpha1.ClusterProviderConfigKind),
			wantErr:   "cannot get the API key Secret",
			wantTrack: 1,
		},
		"MissingKey": {
			objs:      []client.Object{keySecret("crossplane-system", "other", unifitest.Key), cpc(mrNamespace)},
			mg:        dnsRecord(mrNamespace, v1alpha1.ClusterProviderConfigKind),
			wantErr:   `has no key "key"`,
			wantTrack: 1,
		},
		"EmptyKey": {
			objs:      []client.Object{keySecret("crossplane-system", "key", " \n"), cpc(mrNamespace)},
			mg:        dnsRecord(mrNamespace, v1alpha1.ClusterProviderConfigKind),
			wantErr:   "the API key is empty",
			wantTrack: 1,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv := unifitest.New(t)
			kube := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(tc.objs...).Build()
			usage := &tracker{}
			c, err := NewClient(context.Background(), kube, usage, srv.Direct(), tc.mg)
			if usage.tracked != tc.wantTrack {
				t.Errorf("usage tracked %d times, want %d", usage.tracked, tc.wantTrack)
			}
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("NewClient() error = %v, want one containing %q", err, tc.wantErr)
				}
				if strings.Contains(err.Error(), unifitest.Key) {
					t.Fatalf("NewClient() error %q repeats the key", err)
				}
				// A refused managed resource never reaches UniFi.
				if n := len(srv.Requests()); n != 0 {
					t.Fatalf("a refused managed resource sent %d requests to UniFi", n)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewClient() error = %v", err)
			}
			if _, err := c.DNSRecords().List(context.Background()); err != nil {
				t.Fatalf("the client does not authenticate with the Secret's key: %v", err)
			}
		})
	}
}

// TestConnectRefusesBeforeAnyCall drives the connector the managed reconciler
// uses, so the refusal is proven where it matters.
func TestConnectRefusesBeforeAnyCall(t *testing.T) {
	srv := unifitest.New(t)
	kube := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(keySecret("crossplane-system", "key", unifitest.Key), cpc("trusted")).Build()
	usage := &tracker{}
	called := false
	conn := &Connector[*v1alpha1.DNSRecord]{Kube: kube, Usage: usage, Settings: srv.Direct(), External: func(*unifi.Client, client.Reader) managedExternal {
		called = true
		return nil
	}}
	if _, err := conn.Connect(context.Background(), dnsRecord("untrusted", v1alpha1.ClusterProviderConfigKind)); err == nil {
		t.Fatal("Connect() accepted a managed resource from a namespace that is not allowed")
	}
	if called || usage.tracked != 0 || len(srv.Requests()) != 0 {
		t.Fatalf("a refused Connect built a client (%v), tracked usage (%d) or called UniFi (%d)", called, usage.tracked, len(srv.Requests()))
	}
}

func scheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{corev1.AddToScheme, v1alpha1.SchemeBuilder.AddToScheme} {
		if err := add(s); err != nil {
			t.Fatal(err)
		}
	}
	return s
}
