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
	_ resource.ModernManaged = &DNSRecord{}
	_ resource.ManagedList   = &DNSRecordList{}
)

// DNSRecordParameters are the configurable fields of a DNSRecord.
type DNSRecordParameters struct {
	// Name is the full name that the console answers for, such as
	// nas.example.com. Immutable.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=128
	// +kubebuilder:validation:Pattern=`^(\*\.)?([_a-z0-9]([-_a-z0-9]*[_a-z0-9])?\.)*[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="spec.forProvider.name is immutable"
	Name string `json:"name"`

	// Type is the record's type. Immutable.
	// +kubebuilder:validation:Enum=A;AAAA;CNAME;TXT
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="spec.forProvider.type is immutable"
	Type string `json:"type"`

	// Value is an IPv4 address for A, an IPv6 address for AAAA, a host name
	// for CNAME, and the text for TXT.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=256
	Value string `json:"value"`

	// Enabled is whether the console answers with the record. Left unset, it
	// is not managed: a new record is enabled.
	// +optional
	Enabled *bool `json:"enabled,omitempty"`
}

// DNSRecordObservation is the observed state of a DNSRecord.
type DNSRecordObservation struct {
	// Value is the record's live value.
	Value string `json:"value,omitempty"`

	// Enabled is whether the record is enabled.
	Enabled bool `json:"enabled,omitempty"`
}

// DNSRecordSpec defines the desired state of a DNSRecord.
type DNSRecordSpec struct {
	xpv2.ManagedResourceSpec `json:",inline"`
	ForProvider              DNSRecordParameters `json:"forProvider"`
}

// DNSRecordStatus represents the observed state of a DNSRecord.
type DNSRecordStatus struct {
	xpv2.ManagedResourceStatus `json:",inline"`
	AtProvider                 DNSRecordObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,unifi}

// A DNSRecord is a local DNS record of a UniFi site. Its external name is the
// ID of the record. Without one, the provider adopts the record with the same
// name, type and value, and creates the record when none has the same name and
// type. When the site has that name and type with another value, it changes
// nothing and reports it: set the crossplane.io/external-name annotation to the
// ID of the record to take over. So a name and type have one DNSRecord.
type DNSRecord struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   DNSRecordSpec   `json:"spec"`
	Status DNSRecordStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// DNSRecordList contains a list of DNSRecord.
type DNSRecordList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DNSRecord `json:"items"`
}
