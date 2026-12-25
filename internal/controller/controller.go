// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

// Package controller sets up every controller of the provider.
package controller

import (
	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/devantler-tech/provider-unifi/internal/clients/unifi"
	"github.com/devantler-tech/provider-unifi/internal/controller/config"
	"github.com/devantler-tech/provider-unifi/internal/controller/dnsrecord"
	"github.com/devantler-tech/provider-unifi/internal/controller/trafficroute"
	"github.com/devantler-tech/provider-unifi/internal/controller/vpnclient"
)

// SetupGated adds the provider config controllers, and the controller of each
// managed resource kind once its CRD is established.
func SetupGated(mgr ctrl.Manager, o controller.Options, s unifi.Settings) error {
	if err := config.Setup(mgr, o); err != nil {
		return err
	}
	for _, setup := range []func(ctrl.Manager, controller.Options, unifi.Settings) error{
		dnsrecord.SetupGated, trafficroute.SetupGated, vpnclient.SetupGated,
	} {
		if err := setup(mgr, o, s); err != nil {
			return err
		}
	}
	return nil
}
