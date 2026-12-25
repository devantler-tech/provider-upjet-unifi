// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	resource "github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// interface checks to ensure our types conform to the crossplane-runtime interfaces
var (
	_ resource.ModernManaged = &VPNClient{}
	_ resource.ManagedList   = &VPNClientList{}
)

// VPNClientParameters are the configurable fields of a VPNClient.
type VPNClientParameters struct {
	// Name is the name of the VPN client in UniFi. Immutable.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=128
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="spec.forProvider.name is immutable"
	Name string `json:"name"`

	// Subnet is the console's own IPv4 address in the tunnel, such as
	// 192.0.2.2/32.
	// +kubebuilder:validation:Pattern=`^([0-9]{1,3}\.){3}[0-9]{1,3}/[0-9]{1,2}$`
	Subnet string `json:"subnet"`

	// DefaultRoute is whether all of the site's traffic goes through the
	// tunnel. Left unset, it is not managed: a new VPN client
	// carries only the traffic of TrafficRoutes.
	// +optional
	DefaultRoute *bool `json:"defaultRoute,omitempty"`

	// PullDNS is whether the site uses the DNS servers of the VPN. Left
	// unset, it is not managed: a new VPN client does not use them.
	// +optional
	PullDNS *bool `json:"pullDns,omitempty"`

	// WireGuard is how to connect to the VPN server. It replaces an uploaded
	// configuration file.
	WireGuard WireGuardParameters `json:"wireguard"`
}

// WireGuardParameters are the WireGuard settings of a VPNClient.
type WireGuardParameters struct {
	// Interface is the console's port that the tunnel leaves through. Left
	// unset, it is not managed: a new VPN client uses wan.
	// +kubebuilder:validation:Pattern=`^wan[2-9]?$`
	// +optional
	Interface *string `json:"interface,omitempty"`

	// DNSServers are up to two DNS servers for the tunnel. Left unset, they
	// are not managed.
	// +kubebuilder:validation:MaxItems=2
	// +kubebuilder:validation:items:Pattern=`^([0-9]{1,3}\.){3}[0-9]{1,3}$`
	// +listType=atomic
	// +optional
	DNSServers []string `json:"dnsServers,omitempty"`

	// PrivateKeySecretRef names the key of a Secret, in the VPNClient's own
	// namespace, that holds the console's WireGuard private key.
	PrivateKeySecretRef SecretKeyRef `json:"privateKeySecretRef"`

	// Peer is the VPN server.
	Peer WireGuardPeer `json:"peer"`
}

// A WireGuardPeer is the server that a VPNClient connects to.
// +kubebuilder:validation:XValidation:rule="has(self.publicKey) != has(self.publicKeySecretRef)",message="set exactly one of publicKey and publicKeySecretRef"
type WireGuardPeer struct {
	// IP is the server's public IPv4 address.
	// +kubebuilder:validation:Pattern=`^([0-9]{1,3}\.){3}[0-9]{1,3}$`
	IP string `json:"ip"`

	// Port is the server's WireGuard port. Left unset, it is not managed:
	// a new VPN client uses 51820.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	// +optional
	Port *int64 `json:"port,omitempty"`

	// PublicKey is the server's WireGuard public key.
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9+/]{43}=$`
	// +optional
	PublicKey *string `json:"publicKey,omitempty"`

	// PublicKeySecretRef names the key of a Secret, in the VPNClient's own
	// namespace, that holds the server's WireGuard public key.
	// +optional
	PublicKeySecretRef *SecretKeyRef `json:"publicKeySecretRef,omitempty"`
}

// A SecretKeyRef names the key of a Secret in the managed resource's own
// namespace.
type SecretKeyRef struct {
	// Name of the Secret.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// Key of the Secret.
	// +kubebuilder:validation:MinLength=1
	Key string `json:"key"`
}

// VPNClientObservation is the observed state of a VPNClient. It never holds a
// key.
type VPNClientObservation struct {
	// Enabled is whether the VPN client is enabled.
	Enabled bool `json:"enabled,omitempty"`
}

// VPNClientSpec defines the desired state of a VPNClient.
type VPNClientSpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`
	ForProvider              VPNClientParameters `json:"forProvider"`
}

// VPNClientStatus represents the observed state of a VPNClient.
type VPNClientStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`
	AtProvider                 VPNClientObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,unifi}

// A VPNClient is a WireGuard VPN that a UniFi console connects to as a client.
// Its external name is the ID of its network. Without one, the provider adopts
// the one WireGuard VPN client with the same name, and creates it when there is
// none.
type VPNClient struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   VPNClientSpec   `json:"spec"`
	Status VPNClientStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// VPNClientList contains a list of VPNClient.
type VPNClientList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []VPNClient `json:"items"`
}
