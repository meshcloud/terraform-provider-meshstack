#!/usr/bin/env bash
# Checks that a provider release on the Terraform Registry goes back to the release workflow run at
# its tag: registry entry, GPG key and signature, checksums and GitHub artifact attestations.
# Usage: tools/verify-release.sh [VERSION], default the latest version on the registry. Needs curl,
# jq, gpg, gpgv, sha256sum, an authenticated gh and the full git history, which holds the old keys.
set -euo pipefail

repo=meshcloud/terraform-provider-meshstack
registry=https://registry.terraform.io/v1/providers/meshcloud/meshstack
key_file=.github/release-signing-key.asc
release_workflow=$repo/.github/workflows/release.yml
# The release workflow attests its files since the release after this one.
last_unattested=0.29.3

version=${1:-${VERSION:-}}
if [[ -z $version ]]; then
  version=$(curl -fsS "$registry/versions" | jq -r '.versions[].version' | sort -V | tail -n1)
fi
version=${version#v}
tag=v$version
release_url=https://github.com/$repo/releases/download/$tag

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export GNUPGHOME=$work/gnupg
mkdir -m 700 "$GNUPGHOME"

failures=0
pass() { echo "PASS  $*"; }
fail() {
  echo "::error::FAIL  $*"
  failures=$((failures + 1))
}

unattested=false
if [[ $(printf '%s\n' "$version" "$last_unattested" | sort -V | tail -n1) == "$last_unattested" ]]; then
  unattested=true
fi

primary_fingerprints() {
  { gpg --batch --quiet --with-colons --show-keys "$1" 2>/dev/null || true; } | awk -F: '$1 == "pub" { p = 1; next } p && $1 == "fpr" { print $10; p = 0 }' | sort
}

echo "Verifying $repo $tag"

for commit in $(git log --format=%H -- "$key_file"); do
  git show "$commit:$key_file" >"$work/key-$commit.asc" 2>/dev/null || true
done
first_key_commit=$(git log --diff-filter=A --format=%H -- "$key_file" | tail -n1)

curl -fsS "$registry/$version/download/linux/amd64" >"$work/download.json"
filename=$(jq -r .filename "$work/download.json")
registry_shasum=$(jq -r .shasum "$work/download.json")
urls_ok=true
for field in download_url shasums_url shasums_signature_url; do
  url=$(jq -r ".$field" "$work/download.json")
  if [[ $url != "$release_url/"* ]]; then
    fail "registry $field $url is not on the GitHub release $tag"
    urls_ok=false
  fi
done
if [[ $urls_ok == true ]]; then
  pass "registry points to the files of the GitHub release $tag"
fi

jq -r '.signing_keys.gpg_public_keys[].ascii_armor' "$work/download.json" >"$work/registry-keys.asc"
if [[ $unattested == true ]]; then
  key_source="$key_file as first committed in ${first_key_commit:0:8} ($tag predates the committed key)"
  cp "$work/key-$first_key_commit.asc" "$work/committed-key.asc"
else
  key_source="$key_file at $tag"
  if ! gh api -H 'Accept: application/vnd.github.raw' "repos/$repo/contents/$key_file?ref=$tag" >"$work/committed-key.asc"; then
    fail "$tag has no $key_file"
  fi
fi
registry_fingerprints=$(primary_fingerprints "$work/registry-keys.asc")
committed_fingerprints=$(primary_fingerprints "$work/committed-key.asc")
known_fingerprints=$(for key in "$work"/key-*.asc; do primary_fingerprints "$key"; done | sort -u)
missing=$(comm -23 <(echo "$committed_fingerprints") <(echo "$registry_fingerprints"))
unknown=$(comm -13 <(echo "$known_fingerprints") <(echo "$registry_fingerprints"))
if [[ -n $committed_fingerprints && -z $missing && -z $unknown ]]; then
  pass "registry lists the signing key $committed_fingerprints of $key_source, and otherwise only keys from the history of $key_file"
else
  fail "registry signing keys [${registry_fingerprints//$'\n'/ }] must include $key_source [${committed_fingerprints//$'\n'/ }] and no key outside the history of $key_file [${unknown//$'\n'/ }]"
fi

sums=$work/$(basename "$(jq -r .shasums_url "$work/download.json")")
sig=$work/$(basename "$(jq -r .shasums_signature_url "$work/download.json")")
zip=$work/$filename
curl -fsSL -o "$sums" "$(jq -r .shasums_url "$work/download.json")"
curl -fsSL -o "$sig" "$(jq -r .shasums_signature_url "$work/download.json")"
curl -fsSL -o "$zip" "$(jq -r .download_url "$work/download.json")"

if [[ -z $committed_fingerprints ]]; then
  fail "$(basename "$sig") not checked: no committed key"
elif gpg --batch --quiet --dearmor <"$work/committed-key.asc" >"$work/keyring.gpg" &&
  gpgv --keyring "$work/keyring.gpg" "$sig" "$sums" 2>"$work/gpgv.log"; then
  pass "$(basename "$sig") is a valid signature by $key_source"
else
  fail "$(basename "$sig") does not verify with $key_source"
  cat "$work/gpgv.log"
fi

zip_digest=$(sha256sum "$zip" | cut -c1-64)
if [[ $zip_digest == "$registry_shasum" ]] && grep -qxF "$zip_digest  $filename" "$sums"; then
  pass "$filename matches the registry checksum and $(basename "$sums")"
else
  fail "$filename has digest $zip_digest, the registry lists $registry_shasum; $(basename "$sums") lists: $(grep -F "$filename" "$sums" || true)"
fi

attestation_failures=0
for file in "$sig" "$sums" "$zip"; do
  if gh attestation verify "$file" --repo "$repo" --signer-workflow "$release_workflow" \
    --source-ref "refs/tags/$tag" --deny-self-hosted-runners >"$work/attestation.log" 2>&1; then
    pass "$(basename "$file") has a build provenance attestation from release.yml at $tag"
  elif [[ $unattested == true ]]; then
    echo "SKIP  $(basename "$file") has no attestation, as expected: $tag was released before the release workflow attested its files"
    attestation_failures=$((attestation_failures + 1))
  else
    fail "$(basename "$file") has no valid attestation from release.yml at $tag"
    cat "$work/attestation.log"
  fi
done

if ((failures > 0)); then
  echo "$failures check(s) failed for $tag."
  exit 1
fi
if ((attestation_failures > 0)); then
  echo "All checks passed for $tag, except the attestations that a release up to $last_unattested does not have."
else
  echo "All checks passed for $tag."
fi
