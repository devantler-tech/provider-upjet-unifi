# AGENTS.md — provider-unifi

Conventions for AI agents in this repository. `CLAUDE.md` only points here. The monorepo's root
[`AGENTS.md`](https://github.com/devantler-tech/monorepo/blob/main/AGENTS.md) holds the shared
engineering contract; the rules below are specific to this repository.

## What this repo is

A native [Crossplane](https://crossplane.io) provider for Ubiquiti UniFi, hand-written in Go on
crossplane-runtime v2. It manages `DNSRecord`, `TrafficRoute` and `VPNClient` in the API group
`unifi.m.crossplane.io`, version `v1alpha1`. Version 1 was `provider-upjet-unifi`, generated from a
Terraform provider; nothing of it is left.

## Repository layout

| Path                                         | Contents                                                                  |
|----------------------------------------------|---------------------------------------------------------------------------|
| `apis/v1alpha1/*_types.go`                   | the kinds and provider configs: fields, validation and CEL rules          |
| `apis/v1alpha1/zz_generated.*`               | **generated** methods                                                     |
| `package/crds/**`                            | **generated** CRDs                                                        |
| `apis/validation_test.go`                    | checks the examples and the rules against the CRDs, without a cluster     |
| `internal/clients/unifi`                     | the client of the UniFi API; `unifitest` is a fake console for tests      |
| `internal/controller/reconciler/external.go` | observe, adopt, create, update and delete, shared by every kind           |
| `internal/controller/<kind>`                 | how one kind maps to the API                                              |
| `internal/controller/controller_test.go`     | the scenarios of every kind against the fake console                      |
| `examples/**`                                | install, provider configs and one example per kind                        |

To add a kind, write its type, describe it as a `reconciler.API`, and add scenarios.

## Behaviour that must not regress

- **An update sends the whole object back.** The console replaces an object on `PUT`, so the client
  reads it first and changes only the managed fields (`TestUpdateKeepsUnknownFields`).
- **A failure is never "does not exist".** Only a list that was read and lacks the object says so.
  Anything else would create duplicates (`TestGetNeverMistakesAFailureForAMissingObject`).
- **The provider never guesses.** Several consoles, networks or matching objects are an error, and so
  is a DNS name with another value.
- **No secret leaves the client.** A network holds VPN keys, so errors carry only a status and an
  error code, a diff only field names, and the status no key (`TestErrorsHoldNoSecret`).
- **No Kubernetes object decides where the API key is sent.** The address is `api.ui.com` or the
  `--controller-url` argument, over `https`, without redirects or a proxy.
- **Secrets are read only in the resource's own namespace,** except the one a `ClusterProviderConfig`
  names, which works only for `spec.allowedNamespaces`.

## Validate before every PR

```sh
(cd apis && go generate ./...) && git diff --exit-code   # after a commit: no drift
go vet ./...
go test ./...
golangci-lint run ./...
for t in scripts/*test.sh; do sh "$t"; done
```

## Maintenance

The roadmap is this repository's GitHub issues. Releases follow the pull request titles, and publish
`ghcr.io/devantler-tech/provider-unifi`. The UniFi API is not documented by Ubiquiti: when a console
update changes a field, fix the client and teach `unifitest` the same behaviour.
