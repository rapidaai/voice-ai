#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

export FLOW_FIXTURE_ID='8100502'
export FLOW_PROJECT_ID='8101502'
export FLOW_EMAIL='ci-flow-create-endpoint-react@example.invalid'
export FLOW_TOKEN='ci-flow-create-endpoint-react-token'
export FLOW_ORGANIZATION='CI Create Endpoint React Organization'
export FLOW_PROJECT='CI Create Endpoint React Project'
export FLOW_ENDPOINT='CI React Endpoint'
export FLOW_EXPECTED_COUNT='20'
export FLOW_OBSERVER_API_KEY_ID='8103502'
export FLOW_OBSERVER_API_KEY='ci-flow-create-endpoint-react-observer-key'

cleanup() {
  cleanup_endpoint_project_fixture
}

register_flow_cleanup cleanup
cleanup_endpoint_fixture
seed_project_fixture
seed_project_api_key_fixture observer_client "$FLOW_OBSERVER_API_KEY_ID" \
  'CI create endpoint observer key' "$FLOW_OBSERVER_API_KEY"

run_flow_process timeout 120s node "$script_directory/create-endpoint-provider.js"
verify_endpoint_provider_fixture
