#!/usr/bin/env bash
set -euo pipefail

script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)

echo "Waiting until provider is healthy..."
"$KUBECTL" wait provider.pkg --all --for condition=Healthy --timeout=5m

echo "Waiting for Crossplane and provider deployments..."
"$KUBECTL" -n crossplane-system wait --for=condition=Available deployment --all --timeout=5m

echo "Starting the disposable UniFi controller..."
"$KUBECTL" apply -f "$script_dir/unifi-controller.yaml"
"$KUBECTL" -n crossplane-system rollout status deployment/unifi-test-controller --timeout=5m

echo "Creating the test controller credential secret..."
# Use the built-in simulation account from the upstream v0.59.0 acceptance tests.
"$KUBECTL" -n crossplane-system create secret generic provider-secret \
  --from-file=credentials=/dev/stdin --dry-run=client -o yaml <<'JSON' | "$KUBECTL" apply -f -
{
  "api_url": "https://unifi-test-controller.crossplane-system.svc:8443",
  "username": "admin",
  "password": "admin",
  "site": "default",
  "allow_insecure": "true",
  "cloud_connector": "false"
}
JSON

echo "Creating a default provider config..."
"$KUBECTL" apply -f - <<'EOF'
apiVersion: unifi.unifi.crossplane.io/v1beta1
kind: ProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: Secret
    secretRef:
      name: provider-secret
      namespace: crossplane-system
      key: credentials
EOF

echo "Creating a default cluster provider config (v2-style)..."
"$KUBECTL" apply -f - <<'EOF'
apiVersion: unifi.m.unifi.crossplane.io/v1beta1
kind: ClusterProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: Secret
    secretRef:
      name: provider-secret
      namespace: crossplane-system
      key: credentials
EOF
