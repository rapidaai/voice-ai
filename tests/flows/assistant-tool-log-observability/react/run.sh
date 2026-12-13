#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"
# shellcheck disable=SC1091
. "$script_directory/../fixture.sh"

export FLOW_FIXTURE_ID='8800102'
export FLOW_PROJECT_ID='8801102'
export FLOW_OBSERVER_API_KEY_ID='8802102'
export FLOW_RUNTIME_API_KEY_ID='8803102'
export FLOW_ASSISTANT_ID='8804102'
export FLOW_CONVERSATION_ID='8805102'
export FLOW_TOOL_LOG_ID='8806102'
export FLOW_EMAIL='ci-flow-tool-log-react@example.invalid'
export FLOW_TOKEN='ci-flow-tool-log-react-token'
export FLOW_OBSERVER_API_KEY='ci-flow-tool-log-react-observer-key'
export FLOW_RUNTIME_API_KEY='ci-flow-tool-log-react-runtime-key'
export FLOW_ORGANIZATION='CI Tool Log React Organization'
export FLOW_PROJECT='CI Tool Log React Project'

register_flow_cleanup cleanup_tool_log_fixture
cleanup_tool_log_fixture
seed_project_fixture
seed_project_api_key_fixture observer_client "$FLOW_OBSERVER_API_KEY_ID" \
  'CI tool log observer key' "$FLOW_OBSERVER_API_KEY"
seed_project_api_key_fixture runtime_invoker "$FLOW_RUNTIME_API_KEY_ID" \
  'CI tool log runtime key' "$FLOW_RUNTIME_API_KEY"
seed_tool_log_fixture

run_flow_process timeout 30s node "$script_directory/assistant-tool-log-observability.js"
verify_tool_log_fixture
