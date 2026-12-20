// Package providerconfig reconciles namespaced provider configuration and shared cluster configuration.
package providerconfig

import (
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	"github.com/crossplane/upjet/v2/pkg/controller"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/devantler-tech/provider-upjet-unifi/apis/namespaced/v1beta1"
	"github.com/devantler-tech/provider-upjet-unifi/internal/controller/providerconfig"
)

// Setup adds a controller that reconciles ProviderConfigs and ClusterProviderConfigs
// by accounting for their current usage.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	if err := setup(mgr, o, &v1beta1.ClusterProviderConfig{}, v1beta1.ClusterProviderConfigGroupVersionKind); err != nil {
		return err
	}

	return setup(mgr, o, &v1beta1.ProviderConfig{}, v1beta1.ProviderConfigGroupVersionKind)
}

func setup(mgr ctrl.Manager, o controller.Options, config client.Object, configKind schema.GroupVersionKind) error {
	kinds := resource.ProviderConfigKinds{
		Config:    configKind,
		Usage:     v1beta1.ProviderConfigUsageGroupVersionKind,
		UsageList: v1beta1.ProviderConfigUsageListGroupVersionKind,
	}

	return providerconfig.Setup(mgr, o, kinds, config, &v1beta1.ProviderConfigUsage{})
}

// SetupGated adds a controller that reconciles ProviderConfigs and ClusterProviderConfigs
// by accounting for their current usage.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	o.Gate.Register(func() {
		if err := Setup(mgr, o); err != nil {
			mgr.GetLogger().Error(err, "unable to setup reconcilers", "gvk", v1beta1.ClusterProviderConfigGroupVersionKind.String(), "gvk", v1beta1.ProviderConfigGroupVersionKind.String())
		}
	}, v1beta1.ClusterProviderConfigGroupVersionKind, v1beta1.ProviderConfigGroupVersionKind, v1beta1.ProviderConfigUsageGroupVersionKind)
	return nil
}

// SetupWebhookWithManager is part of the setup contract the generated aggregator calls for every
// controller package. ProviderConfigs have a single API version, so there is no conversion
// webhook to register.
func SetupWebhookWithManager(_ ctrl.Manager) error {
	return nil
}
