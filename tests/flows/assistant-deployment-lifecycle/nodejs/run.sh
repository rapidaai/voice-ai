#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

export FLOW_FIXTURE_ID='8300101'
export FLOW_PROJECT_ID='8301101'
export FLOW_OBSERVER_API_KEY_ID='8303101'
export FLOW_EMAIL='ci-flow-deployment-lifecycle-nodejs@example.invalid'
export FLOW_TOKEN='ci-flow-deployment-lifecycle-nodejs-token'
export FLOW_API_KEY='ci-flow-deployment-lifecycle-nodejs-api-key'
export FLOW_OBSERVER_API_KEY='ci-flow-deployment-lifecycle-nodejs-observer-key'
export FLOW_ORGANIZATION='CI Deployment Lifecycle Node Organization'
export FLOW_PROJECT='CI Deployment Lifecycle Node Project'
export FLOW_ASSISTANT='CI Node Deployment Assistant'
export FLOW_EXPECTED_DEPLOYMENTS='4'
export FLOW_EXPECTED_ACTIVE_DEPLOYMENTS='0'
export FLOW_EXPECTED_INACTIVE_DEPLOYMENTS='2'

register_flow_cleanup cleanup_project_fixture
seed_project_fixture
seed_project_api_key_fixture
seed_project_api_key_fixture observer_client "$FLOW_OBSERVER_API_KEY_ID" \
  'CI deployment observer key' "$FLOW_OBSERVER_API_KEY"

run_flow_process timeout 45s node "$script_directory/assistant-deployment-lifecycle.js"
verify_assistant_deployment_lifecycle_fixture
