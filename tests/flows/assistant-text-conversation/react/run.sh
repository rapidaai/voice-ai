#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"
# shellcheck disable=SC1091
. "$script_directory/../fixture.sh"

export FLOW_FIXTURE_ID='8700102'
export FLOW_PROJECT_ID='8701102'
export FLOW_VAULT_ID='8702102'
export FLOW_OBSERVER_API_KEY_ID='8703102'
export FLOW_AUTOMATION_API_KEY_ID='8704102'
export FLOW_RUNTIME_API_KEY_ID='8705102'
export FLOW_MOCK_PORT='18172'
FLOW_MOCK_HOST=${FLOW_MOCK_HOST:-$(hostname -i | awk '{print $1}')}
FLOW_MOCK_AUTHORITY=$(format_flow_ari_host "$FLOW_MOCK_HOST")
export FLOW_MOCK_URL="http://$FLOW_MOCK_AUTHORITY:$FLOW_MOCK_PORT"
export FLOW_MOCK_TOKEN='ci-flow-text-conversation-react-llm'
export FLOW_EMAIL='ci-flow-text-conversation-react@example.invalid'
export FLOW_TOKEN='ci-flow-text-conversation-react-token'
export FLOW_API_KEY='ci-flow-text-conversation-react-api-key'
export FLOW_OBSERVER_API_KEY='ci-flow-text-conversation-react-observer-key'
export FLOW_AUTOMATION_API_KEY='ci-flow-text-conversation-react-automation-key'
export FLOW_RUNTIME_API_KEY='ci-flow-text-conversation-react-runtime-key'
export FLOW_ORGANIZATION='CI Text Conversation React Organization'
export FLOW_PROJECT='CI Text Conversation React Project'
export FLOW_ASSISTANT='CI React Text Assistant'
export FLOW_USER_TEXT='What is the CI order status?'
export FLOW_ASSISTANT_REPLY='The CI order is ready for pickup.'
export FLOW_EXPECTED_CONVERSATIONS='2'

register_flow_cleanup cleanup_text_conversation_fixture
cleanup_text_conversation_fixture
seed_project_fixture
seed_project_api_key_fixture
seed_project_api_key_fixture observer_client "$FLOW_OBSERVER_API_KEY_ID" \
  'CI text conversation observer key' "$FLOW_OBSERVER_API_KEY"
seed_project_api_key_fixture automation_client "$FLOW_AUTOMATION_API_KEY_ID" \
  'CI text conversation automation key' "$FLOW_AUTOMATION_API_KEY"
seed_project_api_key_fixture runtime_invoker "$FLOW_RUNTIME_API_KEY_ID" \
  'CI text conversation runtime-only key' "$FLOW_RUNTIME_API_KEY"
seed_text_conversation_vault

run_flow_process timeout 120s node "$script_directory/assistant-text-conversation.js"
verify_text_conversation_fixture
