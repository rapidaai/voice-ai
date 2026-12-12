#!/usr/bin/env bash
set -Eeuo pipefail

baseline_directory=${1:?usage: check-compatibility.sh BASELINE_DIRECTORY}
current_openapi_directory=openapi/artifacts
baseline_openapi_directory=${baseline_directory}/openapi/artifacts
generator=$(pwd)/scripts/contracts/protobuf-descriptor/main.go
working_directory=$(mktemp -d "${RUNNER_TEMP:-/tmp}/contract-compatibility.XXXXXX")
current_protobuf_image=${working_directory}/current-protos.binpb
baseline_protobuf_image=${working_directory}/baseline-protos.binpb
protobuf_breaking_output=${working_directory}/protobuf-breaking.txt
approved_protobuf_breaks=scripts/contracts/approved-protobuf-breaks.txt
trap 'rm -rf "${working_directory}"' EXIT

for required_file in \
  go.mod \
  go.sum \
  "${current_openapi_directory}/assistant-api.yaml" \
  "${current_openapi_directory}/talk-api.yaml" \
  "${current_openapi_directory}/common.yaml" \
  "${generator}" \
  "${baseline_directory}/go.mod" \
  "${baseline_directory}/go.sum" \
  "${baseline_openapi_directory}/assistant-api.yaml" \
  "${baseline_openapi_directory}/talk-api.yaml" \
  "${baseline_openapi_directory}/common.yaml"; do
  test -f "${required_file}" || {
    echo "Missing required contract file: ${required_file}" >&2
    exit 1
  }
done

test -x ./scripts/contracts/bin/buf
test -x ./scripts/contracts/bin/oasdiff
compgen -G 'protos/*.go' >/dev/null || {
  echo "Missing current tracked protobuf Go files" >&2
  exit 1
}
compgen -G "${baseline_directory}/protos/*.go" >/dev/null || {
  echo "Missing baseline tracked protobuf Go files" >&2
  exit 1
}

python3 openapi/scripts/generate_assistant_postman_collection.py --check

./scripts/contracts/bin/oasdiff breaking \
  "${baseline_openapi_directory}/assistant-api.yaml" \
  "${current_openapi_directory}/assistant-api.yaml"
./scripts/contracts/bin/oasdiff breaking \
  "${baseline_openapi_directory}/talk-api.yaml" \
  "${current_openapi_directory}/talk-api.yaml"

go run "${generator}" --output "${current_protobuf_image}"
(
  cd "${baseline_directory}"
  go run "${generator}" --output "${baseline_protobuf_image}"
)

test -s "${current_protobuf_image}"
test -s "${baseline_protobuf_image}"
current_protobuf_sha=$(sha256sum "${current_protobuf_image}" | awk '{ print $1 }')
baseline_protobuf_sha=$(sha256sum "${baseline_protobuf_image}" | awk '{ print $1 }')
if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then
  {
    echo
    echo "## Protobuf Compatibility"
    echo
    echo "- Current descriptor SHA-256: \`${current_protobuf_sha}\`"
    echo "- Baseline descriptor SHA-256: \`${baseline_protobuf_sha}\`"
  } >> "${GITHUB_STEP_SUMMARY}"
fi

set +e
./scripts/contracts/bin/buf breaking "${current_protobuf_image}" \
  --against "${baseline_protobuf_image}" >"${protobuf_breaking_output}" 2>&1
protobuf_breaking_status=$?
set -e

if (( protobuf_breaking_status == 0 )); then
  exit 0
fi
if (( protobuf_breaking_status != 100 )); then
  cat "${protobuf_breaking_output}" >&2
  exit "${protobuf_breaking_status}"
fi

test -f "${approved_protobuf_breaks}" || {
  cat "${protobuf_breaking_output}" >&2
  echo "Protobuf compatibility failed without an approved break record" >&2
  exit 100
}

approved_rfc=$(sed -n 's/^# RFC: //p' "${approved_protobuf_breaks}")
approved_baseline_sha=$(sed -n 's/^# Baseline descriptor SHA-256: //p' "${approved_protobuf_breaks}")
approved_current_sha=$(sed -n 's/^# Current descriptor SHA-256: //p' "${approved_protobuf_breaks}")
approved_breaking_output=${working_directory}/approved-protobuf-breaking.txt
sed '/^#/d; /^[[:space:]]*$/d' "${approved_protobuf_breaks}" >"${approved_breaking_output}"

if ! [[ ${approved_rfc} =~ ^rfcs/[0-9]{4}-[a-z0-9-]+\.md$ ]] ||
  ! grep -Fxq -- '- Status: Accepted' "${approved_rfc}" ||
  [[ ${approved_baseline_sha} != "${baseline_protobuf_sha}" ]] ||
  [[ ${approved_current_sha} != "${current_protobuf_sha}" ]] ||
  ! cmp -s "${approved_breaking_output}" "${protobuf_breaking_output}"; then
  cat "${protobuf_breaking_output}" >&2
  echo "Protobuf compatibility differs from the accepted break record" >&2
  exit 100
fi

echo "Approved protobuf contract break: ${approved_rfc}"
