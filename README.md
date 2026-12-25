# provider-unifi

`provider-unifi` lets you manage parts of a **Ubiquiti UniFi** network as Kubernetes resources: local
DNS records, traffic routes and WireGuard VPN clients. It is for people who already run
[Crossplane](https://crossplane.io/), a Kubernetes add-on that keeps external systems in line with
resources you declare, and who want their UniFi console configured from Git instead of by hand.

This makes the console answer `nas.example.com` with a local address:

```yaml
apiVersion: unifi.m.crossplane.io/v1alpha1
kind: DNSRecord
metadata:
  name: nas
  namespace: unifi-admin
spec:
  forProvider:
    name: nas.example.com
    type: A
    value: 192.0.2.10
```

The cluster needs no network path to the console. By default the provider goes through the UniFi
cloud, so nothing at home or in the office has to be opened to the internet.

## Install

You need a Kubernetes cluster with Crossplane v2, and a console that runs UniFi OS 5.0.3 or newer.
Apply [`examples/install.yaml`](examples/install.yaml):

```sh
kubectl apply -f https://raw.githubusercontent.com/devantler-tech/provider-unifi/main/examples/install.yaml
kubectl get providers.pkg.crossplane.io provider-unifi
```

The provider is ready when the second command shows `INSTALLED` and `HEALTHY` as `True`. Installing
it only adds resource types; nothing reaches your console until you configure a key and create a
resource.

If your Crossplane does not activate new resource types by default, list
`*.unifi.m.crossplane.io` in a `ManagedResourceActivationPolicy`.

## Configure

1. Create an API key with write access at [unifi.ui.com](https://unifi.ui.com), under **API**. Its
   account must own exactly one console: the provider refuses to guess between several.
2. Put the key in the `Secret` in [`secret.yaml`](examples/providerconfig/secret.yaml) and apply it.
   Keep the filled-in file out of Git.
3. Apply [`clusterproviderconfig.yaml`](examples/providerconfig/clusterproviderconfig.yaml), and list
   the namespaces that may use the key.

**Whoever may create these resources in a listed namespace can change your network.** List only
namespaces that your administrators alone can write to. To keep the key and the resources in one
namespace, use a [`ProviderConfig`](examples/providerconfig/providerconfig.yaml) instead.

To reach a console directly, set the provider's `--controller-url` argument to its `https` address.
The console needs a certificate that the provider trusts, and the key must come from that console.

## Create resources

| Resource       | Example                                         | What it manages                                                |
|----------------|-------------------------------------------------|----------------------------------------------------------------|
| `DNSRecord`    | [dnsrecord.yaml](examples/dnsrecord.yaml)       | an `A`, `AAAA`, `CNAME` or `TXT` record that the console serves |
| `VPNClient`    | [vpnclient.yaml](examples/vpnclient.yaml)       | a WireGuard VPN that the console connects to                   |
| `TrafficRoute` | [trafficroute.yaml](examples/trafficroute.yaml) | which addresses or domains leave through which network         |

A `TrafficRoute` names its network, for example a `VPNClient`, so you never copy an ID.

- **What already exists is adopted.** A `DNSRecord` adopts the record with the same name, type and
  value. A `VPNClient` and a `TrafficRoute` adopt the one with the same name or description.
- **Nothing is taken by accident.** When a DNS name already has another value, or several objects
  match, the resource reports it and changes nothing. Set the `crossplane.io/external-name`
  annotation to the ID of the object to take over.
- **Settings you leave out stay as they are.** An update changes only the fields that differ.
- **Deleting a resource deletes the object in UniFi.** To keep it, leave `Delete` out of
  `spec.managementPolicies`. With `[Observe]` alone the provider only reads,
  and a `VPNClient` does not need its keys.
- **A new VPN key may need a second change.** If your console hides the private key, the provider sees
  no difference when only the key in the Secret changes, and sends it with the next other change.

## Move from provider-upjet-unifi

Version 2 replaces the generated `provider-upjet-unifi`. That package gets no more releases, and its
other kinds have no replacement: open an [issue](https://github.com/devantler-tech/provider-unifi/issues)
if you need one.

| Before         | Now                                                               |
|----------------|-------------------------------------------------------------------|
| `Record`       | `DNSRecord`: `recordType` is `type`                               |
| `Client`       | `VPNClient`                                                       |
| `TrafficRoute` | `destination.ip` is `addresses`, and `networkId` is `networkName` |

Your console keeps its records, routes and VPNs if you follow this order. **Do not change the package
of the installed provider to version 2:** Crossplane refuses it, and nothing manages UniFi until you
change it back.

1. Remove `Delete` from `spec.managementPolicies` of every old resource. A policy of `["*"]` includes
   it, so list the others instead: `[Observe, Create, Update, LateInitialize]`.
2. While the old provider still runs, delete the old resources, and then its `ProviderConfig` and
   `ClusterProviderConfig` objects. If a tool such as Flux applies them from Git, remove them there.
   Wait until they are gone.
3. Give every traffic route without a description one in UniFi. The new provider finds a route by it.
4. Uninstall the old provider, and wait until
   `kubectl get crds | grep unifi.m.crossplane.io` shows nothing.
5. [Install](#install) and [configure](#configure) this provider. Its Secret holds only the API key,
   not JSON, and the site is `spec.site` of the configuration, not a field of each resource.
6. Apply the new resources with `managementPolicies: [Observe]`. One that is `READY` has found
   its object in UniFi, and one that finds none reports an error. Then allow the other actions.

## Contribute

[CONTRIBUTING.md](CONTRIBUTING.md) covers a first change and the checks. Report a bug in an
[issue](https://github.com/devantler-tech/provider-unifi/issues), and a security vulnerability
[privately](https://github.com/devantler-tech/provider-unifi/security/advisories/new).

## License

Apache-2.0, see [`LICENSE`](LICENSE).
