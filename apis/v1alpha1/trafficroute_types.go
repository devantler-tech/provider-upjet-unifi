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
	_ resource.ModernManaged = &TrafficRoute{}
	_ resource.ManagedList   = &TrafficRouteList{}
)

// TrafficRouteParameters are the configurable fields of a TrafficRoute.
// +kubebuilder:validation:XValidation:rule="has(self.addresses) != has(self.domains)",message="set exactly one of spec.forProvider.addresses and spec.forProvider.domains"
type TrafficRouteParameters struct {
	// Description is the name of the route in UniFi. Immutable.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=128
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="spec.forProvider.description is immutable"
	Description string `json:"description"`

	// NetworkName is the name of the network, such as a VPNClient's
	// spec.forProvider.name, that the traffic leaves through. The site must
	// have exactly one network with that name.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=128
	NetworkName string `json:"networkName"`

	// Addresses are the destination IP addresses and subnets, such as
	// 192.0.2.0/24.
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=256
	// +kubebuilder:validation:items:MaxLength=43
	// +kubebuilder:validation:items:Pattern=`^[0-9a-fA-F:.]+(/[0-9]{1,3})?$`
	// +listType=set
	// +optional
	Addresses []string `json:"addresses,omitempty"`

	// Domains are the destination domain names.
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=256
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=253
	// +listType=set
	// +optional
	Domains []string `json:"domains,omitempty"`

	// Enabled is whether the route is in use. Left unset, it is not managed:
	// a new route is enabled.
	// +optional
	Enabled *bool `json:"enabled,omitempty"`
}

// TrafficRouteObservation is the observed state of a TrafficRoute.
type TrafficRouteObservation struct {
	// Enabled is whether the route is enabled.
	Enabled bool `json:"enabled,omitempty"`
}

// TrafficRouteSpec defines the desired state of a TrafficRoute.
type TrafficRouteSpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`
	ForProvider              TrafficRouteParameters `json:"forProvider"`
}

// TrafficRouteStatus represents the observed state of a TrafficRoute.
type TrafficRouteStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`
	AtProvider                 TrafficRouteObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,unifi}

// A TrafficRoute sends the traffic of every client of a UniFi site to some
// destinations through a chosen network. Its external name is the ID of the
// route. Without one, the provider adopts the one route with the same
// description, and creates the route when there is none.
type TrafficRoute struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TrafficRouteSpec   `json:"spec"`
	Status TrafficRouteStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TrafficRouteList contains a list of TrafficRoute.
type TrafficRouteList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TrafficRoute `json:"items"`
}
