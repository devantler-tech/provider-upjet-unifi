# Contributing to provider-unifi

Discuss a substantial change in an [issue](https://github.com/devantler-tech/provider-unifi/issues)
first. Report a vulnerability through the private
[Report a vulnerability](https://github.com/devantler-tech/provider-unifi/security/advisories/new)
form, never in an issue or pull request.

## Make a change

You need Git and Go (the version in [`go.mod`](go.mod)). You need no cluster, console or API key: the
tests run against a fake console.

```sh
git clone https://github.com/YOUR-LOGIN/provider-unifi.git
cd provider-unifi
go test ./...
```

`apis/v1alpha1/zz_generated.*` and `package/crds/**` are generated. After you change a type in
`apis/v1alpha1/*_types.go`, regenerate them and commit the result:

```sh
(cd apis && go generate ./...)
```

Run `golangci-lint run ./...` before you submit. [AGENTS.md](AGENTS.md) describes the layout and the
behaviour that must not change. CI runs every check, and also applies the examples to a throwaway
cluster.

Never commit an API key, a WireGuard key or a console's address, and never test against a console
you do not own.

## Submit it

Sign your commits and stage only the files you changed. The title of the pull request is a
[Conventional Commit](https://www.conventionalcommits.org), because it decides the next version.
Open the pull request as a **draft**, say what was wrong and what is better now, and disclose AI
assistance. CI and a review of the latest commit must pass before it is merged. Follow the
[code of conduct](CODE_OF_CONDUCT.md).
