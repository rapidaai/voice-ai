#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

export FLOW_FIXTURE_ID='8100401'
export FLOW_PROJECT_ID='8101401'
export FLOW_VAULT_ID='8102401'
export FLOW_OBSERVER_API_KEY_ID='8103401'
export FLOW_ARI_PORT='18101'
FLOW_ARI_HOST=${FLOW_ARI_HOST:-$(hostname -i | awk '{print $1}')}
FLOW_ARI_AUTHORITY=$(format_flow_ari_host "$FLOW_ARI_HOST")
export FLOW_ARI_URL="http://$FLOW_ARI_AUTHORITY:$FLOW_ARI_PORT"
export FLOW_EMAIL='ci-flow-phone-call-nodejs@example.invalid'
export FLOW_TOKEN='ci-flow-phone-call-nodejs-token'
export FLOW_API_KEY='ci-flow-phone-call-nodejs-api-key'
export FLOW_OBSERVER_API_KEY='ci-flow-phone-call-nodejs-observer-key'
export FLOW_ORGANIZATION='CI Phone Call Node Organization'
export FLOW_PROJECT='CI Phone Call Node Project'
export FLOW_ASSISTANT='CI Node Phone Assistant'
export FLOW_FROM_NUMBER='ci-node-caller'
export FLOW_TO_NUMBER='ci-node-destination'
export FLOW_EXPECTED_ACTIVE_PHONE_DEPLOYMENTS='0'
export FLOW_EXPECTED_INACTIVE_PHONE_DEPLOYMENTS='2'
export FLOW_EXPECTED_PHONE_OPTIONS='4'
export FLOW_EXPECTED_CONVERSATION_METRICS='2'
export FLOW_EXPECTED_CONVERSATIONS='6'
export FLOW_EXPECTED_CALL_CONTEXTS='6'

register_flow_cleanup cleanup_project_fixture
seed_project_fixture
seed_project_api_key_fixture
seed_project_api_key_fixture observer_client "$FLOW_OBSERVER_API_KEY_ID" \
  'CI phone flow observer key' "$FLOW_OBSERVER_API_KEY"
seed_asterisk_vault_fixture

run_flow_process timeout 30s node "$script_directory/create-assistant-deployment-phone-call.js"
verify_assistant_phone_call_fixture
