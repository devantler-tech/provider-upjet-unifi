// Package providerconfig reconciles cluster-scoped provider configuration.
package providerconfig

import (
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/crossplane/upjet/v2/pkg/controller"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/devantler-tech/provider-upjet-unifi/apis/cluster/v1beta1"
	"github.com/devantler-tech/provider-upjet-unifi/internal/controller/providerconfig"
)

// Setup adds a controller that reconciles ProviderConfigs by accounting for
// their current usage.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	kinds := resource.ProviderConfigKinds{
		Config:    v1beta1.ProviderConfigGroupVersionKind,
		Usage:     v1beta1.ProviderConfigUsageGroupVersionKind,
		UsageList: v1beta1.ProviderConfigUsageListGroupVersionKind,
	}

	return providerconfig.Setup(mgr, o, kinds, &v1beta1.ProviderConfig{}, &v1beta1.ProviderConfigUsage{})
}

// SetupGated adds a controller that reconciles ProviderConfigs by accounting for
// their current usage.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	o.Gate.Register(func() {
		if err := Setup(mgr, o); err != nil {
			mgr.GetLogger().Error(err, "unable to setup reconcilers", "gvk", v1beta1.ProviderConfigGroupVersionKind.String())
		}
	}, v1beta1.ProviderConfigGroupVersionKind, v1beta1.ProviderConfigUsageGroupVersionKind)
	return nil
}

// SetupWebhookWithManager is part of the setup contract the generated aggregator calls for every
// controller package. ProviderConfigs have a single API version, so there is no conversion
// webhook to register.
func SetupWebhookWithManager(_ ctrl.Manager) error {
	return nil
}
