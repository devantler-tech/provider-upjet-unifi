// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"reflect"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Package type metadata.
const (
	Group   = "unifi.m.crossplane.io"
	Version = "v1alpha1"
)

var (
	// SchemeGroupVersion is group version used to register these objects
	SchemeGroupVersion = schema.GroupVersion{Group: Group, Version: Version}

	// SchemeBuilder is used to add go types to the GroupVersionKind scheme
	SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)
)

// ProviderConfig type metadata.
var (
	ProviderConfigKind             = reflect.TypeOf(ProviderConfig{}).Name()
	ProviderConfigGroupKind        = schema.GroupKind{Group: Group, Kind: ProviderConfigKind}.String()
	ProviderConfigGroupVersionKind = SchemeGroupVersion.WithKind(ProviderConfigKind)
)

// ProviderConfigUsage type metadata.
var (
	ProviderConfigUsageKind             = reflect.TypeOf(ProviderConfigUsage{}).Name()
	ProviderConfigUsageGroupVersionKind = SchemeGroupVersion.WithKind(ProviderConfigUsageKind)

	ProviderConfigUsageListKind             = reflect.TypeOf(ProviderConfigUsageList{}).Name()
	ProviderConfigUsageListGroupVersionKind = SchemeGroupVersion.WithKind(ProviderConfigUsageListKind)
)

// ClusterProviderConfig type metadata.
var (
	ClusterProviderConfigKind             = reflect.TypeOf(ClusterProviderConfig{}).Name()
	ClusterProviderConfigGroupKind        = schema.GroupKind{Group: Group, Kind: ClusterProviderConfigKind}.String()
	ClusterProviderConfigGroupVersionKind = SchemeGroupVersion.WithKind(ClusterProviderConfigKind)
)

// DNSRecord type metadata.
var (
	DNSRecordKind             = reflect.TypeOf(DNSRecord{}).Name()
	DNSRecordGroupKind        = schema.GroupKind{Group: Group, Kind: DNSRecordKind}.String()
	DNSRecordGroupVersionKind = SchemeGroupVersion.WithKind(DNSRecordKind)
)

// TrafficRoute type metadata.
var (
	TrafficRouteKind             = reflect.TypeOf(TrafficRoute{}).Name()
	TrafficRouteGroupKind        = schema.GroupKind{Group: Group, Kind: TrafficRouteKind}.String()
	TrafficRouteGroupVersionKind = SchemeGroupVersion.WithKind(TrafficRouteKind)
)

// VPNClient type metadata.
var (
	VPNClientKind             = reflect.TypeOf(VPNClient{}).Name()
	VPNClientGroupKind        = schema.GroupKind{Group: Group, Kind: VPNClientKind}.String()
	VPNClientGroupVersionKind = SchemeGroupVersion.WithKind(VPNClientKind)
)

// addKnownTypes registers every kind and its list.
func addKnownTypes(s *runtime.Scheme) error {
	s.AddKnownTypes(SchemeGroupVersion,
		&ProviderConfig{}, &ProviderConfigList{},
		&ProviderConfigUsage{}, &ProviderConfigUsageList{},
		&ClusterProviderConfig{}, &ClusterProviderConfigList{},
		&DNSRecord{}, &DNSRecordList{},
		&TrafficRoute{}, &TrafficRouteList{},
		&VPNClient{}, &VPNClientList{},
	)
	metav1.AddToGroupVersion(s, SchemeGroupVersion)
	return nil
}
