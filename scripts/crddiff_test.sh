#!/usr/bin/env bash
# Regression tests for crddiff.sh, the breaking CRD schema gate.
#
# The gate exists to fail a pull request, so most cases here assert that it
# FAILS: on a real breaking change, on a removed CRD, on a tool error, on a base
# it cannot resolve. The breaking and additive cases run the real pinned crddiff
# binary named by $CRDDIFF (`make crddiff.test` builds it), so a pin that stops
# resolving or a tool that stops detecting a removed field fails these tests.

set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
gate="${script_dir}/crddiff.sh"
testdata="${script_dir}/testdata/crddiff"

if [[ -z "${CRDDIFF:-}" || ! -x "${CRDDIFF}" ]]; then
	echo "FAIL: set CRDDIFF to the pinned crddiff binary (run 'make crddiff.test')"
	exit 1
fi

repo="$(mktemp -d)"
trap 'rm -rf "${repo}"' EXIT

git -C "${repo}" init --quiet
mkdir -p "${repo}/crds"
cp "${testdata}/base.yaml" "${repo}/crds/records.yaml"
cp "${testdata}/base.yaml" "${repo}/crds/removed.yaml"
cp "${testdata}/providerconfig.yaml" "${repo}/crds/providerconfigs.yaml"
git -C "${repo}" add crds
git -C "${repo}" -c user.name=test -c user.email=test@example.invalid -c commit.gpgsign=false \
	commit --quiet -m base
git -C "${repo}" tag base

# The two revisions are derived from the one base fixture, so each differs from
# it by exactly the change under test.
# breaking: the base without its optional `ttl` field.
breaking="${repo}/breaking.yaml"
awk '/^ +ttl:$/ {skip=3} skip>0 {skip--; next} {print}' "${testdata}/base.yaml" >"${breaking}"
# additive: the base with a new optional `weight` field after `ttl`.
additive="${repo}/additive.yaml"
awk '{print} /^ +type: number$/ && !done {
	print "                    weight:"
	print "                      description: An optional weight, added by this revision."
	print "                      type: number"
	done=1
}' "${testdata}/base.yaml" >"${additive}"
if grep -q 'ttl:' "${breaking}" || ! grep -q 'weight:' "${additive}"; then
	echo "FAIL: could not derive the revision fixtures from ${testdata}/base.yaml"
	exit 1
fi

# The same two revisions of the provider configuration CRD, which has no
# spec.forProvider: one changes an annotation, the other drops `source`.
annotated="${repo}/annotated.yaml"
sed 's/version: v0.20.1/version: v0.21.0/' "${testdata}/providerconfig.yaml" >"${annotated}"
breaking_config="${repo}/breaking-config.yaml"
awk '/^ +source:$/ {skip=3} skip>0 {skip--; next} {print}' "${testdata}/providerconfig.yaml" >"${breaking_config}"
if cmp -s "${testdata}/providerconfig.yaml" "${annotated}" || grep -q 'source:' "${breaking_config}"; then
	echo "FAIL: could not derive the revision fixtures from ${testdata}/providerconfig.yaml"
	exit 1
fi
# A managed resource whose spec lost forProvider altogether.
no_for_provider="${repo}/no-for-provider.yaml"
sed 's/forProvider/settings/' "${testdata}/base.yaml" >"${no_for_provider}"

# A stand-in for a crddiff that cannot run, such as a pin that no longer resolves.
broken_tool="${repo}/broken-crddiff"
printf '#!/bin/sh\necho "crddiff: failed to load CRDs" >&2\nexit 3\n' >"${broken_tool}"
chmod +x "${broken_tool}"

failures=0
# Passed to the gate as CRDDIFF_ACCEPT_BREAKING; the acceptance cases set it.
accept_breaking=""

# assert_gate <name> <want-exit> <want-output-substring> <tool> <base> [crd...]
assert_gate() {
	local name="$1" want_exit="$2" want_text="$3" tool="$4" base="$5"
	shift 5
	local got_out got_exit=0

	got_out="$(cd "${repo}" && CRDDIFF_ACCEPT_BREAKING="${accept_breaking}" "${gate}" "${base}" "${tool}" "$@" 2>&1)" || got_exit=$?

	if [[ "${got_exit}" != "${want_exit}" ]]; then
		echo "FAIL ${name}: exit ${got_exit}, want ${want_exit}"
		printf '%s\n' "${got_out}"
		failures=$((failures + 1))
		return
	fi
	if [[ "${got_out}" != *"${want_text}"* ]]; then
		echo "FAIL ${name}: output does not contain '${want_text}'"
		printf '%s\n' "${got_out}"
		failures=$((failures + 1))
		return
	fi
	echo "ok   ${name}"
}

# reset_tree restores every fixture CRD to its base content.
reset_tree() {
	git -C "${repo}" checkout --quiet base -- crds
}

assert_gate "passes when no CRD changed" 0 "No modified CRDs to check." \
	"${CRDDIFF}" base

reset_tree
cp "${additive}" "${repo}/crds/records.yaml"
assert_gate "passes an added optional field" 0 "No breaking CRD schema changes." \
	"${CRDDIFF}" base crds/records.yaml

reset_tree
cp "${breaking}" "${repo}/crds/records.yaml"
assert_gate "fails a removed field and names it" 1 "ttl" \
	"${CRDDIFF}" base crds/records.yaml

reset_tree
cp "${annotated}" "${repo}/crds/providerconfigs.yaml"
assert_gate "passes a provider configuration CRD whose schema did not change" 0 "No breaking CRD schema changes." \
	"${CRDDIFF}" base crds/providerconfigs.yaml

reset_tree
cp "${breaking_config}" "${repo}/crds/providerconfigs.yaml"
assert_gate "fails a field removed from a provider configuration CRD" 1 "Deleted property: source" \
	"${CRDDIFF}" base crds/providerconfigs.yaml

reset_tree
cp "${no_for_provider}" "${repo}/crds/records.yaml"
assert_gate "stops when a managed resource loses spec.forProvider" 2 "crddiff could not compare crds/records.yaml" \
	"${CRDDIFF}" base crds/records.yaml

reset_tree
rm "${repo}/crds/removed.yaml"
assert_gate "fails a removed CRD" 1 "crds/removed.yaml exists at the base but has been removed" \
	"${CRDDIFF}" base crds/removed.yaml

reset_tree
cp "${testdata}/base.yaml" "${repo}/crds/new.yaml"
assert_gate "passes a CRD the base does not have" 0 "New CRD crds/new.yaml" \
	"${CRDDIFF}" base crds/new.yaml
rm "${repo}/crds/new.yaml"

reset_tree
cp "${additive}" "${repo}/crds/records.yaml"
assert_gate "stops when the tool cannot complete a comparison" 2 "crddiff could not compare crds/records.yaml" \
	"${broken_tool}" base crds/records.yaml

# Accepting breaking changes passes them, still printing the report, and never
# turns a check that could not run into a pass. Only the exact value "true" counts.
accept_breaking="true"
reset_tree
cp "${breaking}" "${repo}/crds/records.yaml"
assert_gate "accepts a removed field when told to, and still reports it" 0 "Deleted property: ttl" \
	"${CRDDIFF}" base crds/records.yaml

reset_tree
rm "${repo}/crds/removed.yaml"
assert_gate "accepts a removed CRD when told to" 0 "found and accepted" \
	"${CRDDIFF}" base crds/removed.yaml

reset_tree
cp "${additive}" "${repo}/crds/records.yaml"
assert_gate "does not accept a tool failure" 2 "crddiff could not compare crds/records.yaml" \
	"${broken_tool}" base crds/records.yaml

assert_gate "does not accept an unresolvable base" 2 "Cannot resolve the base revision 'no-such-base'" \
	"${CRDDIFF}" no-such-base crds/records.yaml

accept_breaking="1"
reset_tree
cp "${breaking}" "${repo}/crds/records.yaml"
assert_gate "accepts only the exact value true" 1 "Breaking CRD schema changes found; see the report above." \
	"${CRDDIFF}" base crds/records.yaml
accept_breaking=""

reset_tree
assert_gate "stops when the base cannot be resolved" 2 "Cannot resolve the base revision 'no-such-base'" \
	"${CRDDIFF}" no-such-base crds/records.yaml

assert_gate "stops when the base is empty" 2 "Cannot resolve the base revision ''" \
	"${CRDDIFF}" "" crds/records.yaml

assert_gate "stops when the tool is missing" 2 "crddiff is not an executable file" \
	"${repo}/no-such-crddiff" base crds/records.yaml

# A path in neither the tree nor the base means the gate is looking at the wrong
# repository or base; reading it as a new CRD would pass every change unchecked.
assert_gate "stops on a CRD in neither the tree nor the base" 2 "is in neither the working tree nor the base revision" \
	"${CRDDIFF}" base crds/missing.yaml

# The gate sees only the paths CI passes it. changed-files lists a renamed CRD by
# its new path alone, which the gate passes as new, so the old API's removal goes
# unreported unless the step lists a rename as a deletion and an addition.
# shellcheck disable=SC2016 # Ruby program, not shell.
if ruby -r yaml -e '
  steps = YAML.safe_load(File.read(ARGV.fetch(0))).fetch("jobs").values.flat_map { |job| job.fetch("steps", []) }
  step = steps.find { |s| s["id"] == "modified-crds" } or raise "no modified-crds step"
  exit(step.dig("with", "output_renamed_files_as_deleted_and_added").to_s == "true")
' "${script_dir}/../.github/workflows/ci.yml"; then
	echo "ok   CI lists a renamed CRD as its old path deleted"
else
	echo "FAIL CI lists a renamed CRD as its old path deleted: set output_renamed_files_as_deleted_and_added on the modified-crds step"
	failures=$((failures + 1))
fi

if [[ "${failures}" -ne 0 ]]; then
	echo "${failures} test(s) failed"
	exit 1
fi

echo "all crddiff tests passed"
