// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package reconciler

import (
	"context"
	"slices"
	"strings"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/devantler-tech/provider-unifi/internal/clients/unifi"
)

const (
	errRead      = "cannot read from the controller"
	errCreate    = "cannot create in UniFi"
	errUpdate    = "cannot update in UniFi"
	errDelete    = "cannot delete from UniFi"
	errOther     = "the external name is the ID of another object than spec.forProvider names"
	errAmbiguous = "UniFi has %d objects that this could be; set the crossplane.io/external-name annotation to the ID of the one to manage"
	errTaken     = "UniFi has this already with other content; set the crossplane.io/external-name annotation to its ID to take it over"
	errNotSeen   = "the object was not observed"
	errSecret    = "cannot get the Secret %q"
	errSecretKey = "the Secret %q has no value for the key %q"
)

// An API describes how a kind maps to objects of the UniFi API.
type API[T resource.ModernManaged] struct {
	// Collection holds the kind's objects.
	Collection func(c *unifi.Client) unifi.Collection

	// Is reports whether an object is the one that the spec names, by fields
	// of the spec that cannot change.
	Is func(cr T, o unifi.Object) bool

	// Adoptable, if set, reports whether an object that Is accepts may be
	// adopted without its ID.
	Adoptable func(cr T, o unifi.Object) bool

	// Fields returns every field that the spec sets. The object is nil when
	// it is about to be created.
	Fields func(ctx context.Context, in Input[T], live unifi.Object) (unifi.Fields, error)

	// Defaults are more fields of a new object. They are not managed.
	Defaults unifi.Fields

	// Show writes the object to the status, without any secret.
	Show func(cr T, o unifi.Object)
}

// Input is what Fields can read.
type Input[T resource.ModernManaged] struct {
	CR     T
	Client *unifi.Client
	Kube   client.Reader
}

// SetupAPI adds a controller for a kind, described by its API, once its CRD is
// established.
func SetupAPI[T resource.ModernManaged](mgr ctrl.Manager, o controller.Options, s unifi.Settings, k Kind, api API[T]) error {
	k.Options = append(k.Options, managed.WithTypedExternalConnector[T](&Connector[T]{
		Kube:     mgr.GetClient(),
		Usage:    NewUsageTracker(mgr.GetClient()),
		Settings: s,
		External: api.External,
	}))
	return SetupGated(mgr, o, k)
}

// External returns the external client of the kind.
func (a API[T]) External(c *unifi.Client, kube client.Reader) managed.TypedExternalClient[T] {
	return &external[T]{api: a, client: c, kube: kube}
}

// external is made for one reconcile. It keeps the object that Observe found
// and the fields in which it differs from the spec.
type external[T resource.ModernManaged] struct {
	api    API[T]
	client *unifi.Client
	kube   client.Reader

	id    string
	drift unifi.Fields
}

func (e *external[T]) fields(ctx context.Context, cr T, live unifi.Object) (unifi.Fields, error) {
	return e.api.Fields(ctx, Input[T]{CR: cr, Client: e.client, Kube: e.kube}, live)
}

// Observe finds the object by the external name, its ID, or else by the spec,
// and compares it with the spec.
func (e *external[T]) Observe(ctx context.Context, cr T) (managed.ExternalObservation, error) {
	o, err := e.find(ctx, cr)
	if err != nil || o == nil {
		return managed.ExternalObservation{}, err
	}
	e.id = o.ID()
	adopted := meta.GetExternalName(cr) != e.id
	if adopted {
		meta.SetExternalName(cr, e.id)
	}
	e.api.Show(cr, o)
	if meta.WasDeleted(cr) {
		return managed.ExternalObservation{ResourceExists: true}, nil
	}
	cr.SetConditions(xpv2.Available())
	// Reported so that the reconciler saves the ID of an adopted object.
	// Without the LateInitialize policy, the update that adds the finalizer
	// saves it.
	out := managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: true}
	out.ResourceLateInitialized = adopted && allows(cr, xpv2.ManagementActionLateInitialize)
	if !allows(cr, xpv2.ManagementActionUpdate) {
		// Nothing would use a comparison, so what it needs, such as a
		// Secret, does not have to exist.
		return out, nil
	}
	want, err := e.fields(ctx, cr, o)
	if err != nil {
		return managed.ExternalObservation{}, err
	}
	names, err := o.Differs(want)
	if err != nil {
		return managed.ExternalObservation{}, err
	}
	if len(names) > 0 {
		e.drift = want.Only(append(o.Hidden(want), names...))
	}
	out.ResourceUpToDate = len(names) == 0
	// Names only: a value can be a key.
	out.Diff = strings.Join(names, ", ")
	return out, nil
}

// find returns the object that the external name names, or else the one that
// the spec names, or nil when there is none. An object with the external
// name's ID that the spec does not name is an error: it must not be changed.
func (e *external[T]) find(ctx context.Context, cr T) (unifi.Object, error) {
	all, err := e.api.Collection(e.client).List(ctx)
	if err != nil {
		return nil, errors.Wrap(err, errRead)
	}
	if id := meta.GetExternalName(cr); id != "" {
		for _, o := range all {
			if o.ID() != id {
				continue
			}
			if !e.api.Is(cr, o) {
				return nil, errors.New(errOther)
			}
			return o, nil
		}
		if meta.WasDeleted(cr) {
			// It is gone. Another object that the spec names is not the
			// one that this resource managed.
			return nil, nil
		}
	}
	return e.adopt(cr, all)
}

// adopt returns the one object that the spec names, or nil when there is none.
func (e *external[T]) adopt(cr T, all []unifi.Object) (unifi.Object, error) {
	var named, mine []unifi.Object
	for _, o := range all {
		if !e.api.Is(cr, o) {
			continue
		}
		named = append(named, o)
		if e.api.Adoptable == nil || e.api.Adoptable(cr, o) {
			mine = append(mine, o)
		}
	}
	switch {
	case len(mine) == 1:
		return mine[0], nil
	case len(named) == 0 || meta.WasDeleted(cr):
		// Deleting never guesses which object to delete.
		return nil, nil
	case len(mine) > 1:
		return nil, errors.Errorf(errAmbiguous, len(mine))
	default:
		return nil, errors.New(errTaken)
	}
}

// Create creates the object and records its ID as the external name.
func (e *external[T]) Create(ctx context.Context, cr T) (managed.ExternalCreation, error) {
	cr.SetConditions(xpv2.Creating())
	want, err := e.fields(ctx, cr, nil)
	if err != nil {
		return managed.ExternalCreation{}, err
	}
	for name, v := range e.api.Defaults {
		if _, ok := want[name]; !ok {
			want[name] = v
		}
	}
	id, err := e.api.Collection(e.client).Create(ctx, want)
	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, errCreate)
	}
	meta.SetExternalName(cr, id)
	return managed.ExternalCreation{}, nil
}

// Update changes the fields that Observe found to differ, and no others.
func (e *external[T]) Update(ctx context.Context, _ T) (managed.ExternalUpdate, error) {
	if e.id == "" {
		return managed.ExternalUpdate{}, errors.New(errNotSeen)
	}
	if len(e.drift) == 0 {
		return managed.ExternalUpdate{}, nil
	}
	return managed.ExternalUpdate{}, errors.Wrap(e.api.Collection(e.client).Update(ctx, e.id, e.drift), errUpdate)
}

// Delete deletes the object that Observe found.
func (e *external[T]) Delete(ctx context.Context, cr T) (managed.ExternalDelete, error) {
	cr.SetConditions(xpv2.Deleting())
	if e.id == "" {
		return managed.ExternalDelete{}, nil
	}
	return managed.ExternalDelete{}, errors.Wrap(e.api.Collection(e.client).Delete(ctx, e.id), errDelete)
}

func (e *external[T]) Disconnect(context.Context) error { return nil }

// allows reports whether the management policies include an action. Without
// policies every action is allowed.
func allows(mg resource.Managed, action xpv2.ManagementAction) bool {
	p := mg.GetManagementPolicies()
	return len(p) == 0 || slices.Contains(p, xpv2.ManagementActionAll) || slices.Contains(p, action)
}

// SecretValue returns the value of a key of a Secret, without the space around
// it. Its errors never hold the value.
func SecretValue(ctx context.Context, kube client.Reader, namespace, name, key string) (string, error) {
	s := &corev1.Secret{}
	if err := kube.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, s); err != nil {
		return "", errors.Wrapf(err, errSecret, name)
	}
	v := strings.TrimSpace(string(s.Data[key]))
	if v == "" {
		return "", errors.Errorf(errSecretKey, name, key)
	}
	return v, nil
}
