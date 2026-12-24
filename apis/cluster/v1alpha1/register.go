// Package v1alpha1 registers the cluster-scoped UniFi API groups.
package v1alpha1

import (
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Package type metadata.
const (
	Group   = "unifi.unifi.crossplane.io"
	Version = "v1alpha1"
)

var (
	// SchemeGroupVersion is group version used to register these objects
	SchemeGroupVersion = schema.GroupVersion{Group: Group, Version: Version}

	// SchemeBuilder has no kinds of its own to add. The generated code expects it to exist.
	SchemeBuilder = runtime.NewSchemeBuilder()
)
