#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"
# shellcheck disable=SC1091
. "$script_directory/../fixture.sh"

export FLOW_FIXTURE_ID='8600102'
export FLOW_PROJECT_ID='8601102'
export FLOW_OBSERVER_API_KEY_ID='8602102'
export FLOW_RUNTIME_API_KEY_ID='8603102'
export FLOW_EMAIL='ci-flow-knowledge-base-react@example.invalid'
export FLOW_TOKEN='ci-flow-knowledge-base-react-token'
export FLOW_API_KEY='ci-flow-knowledge-base-react-api-key'
export FLOW_OBSERVER_API_KEY='ci-flow-knowledge-base-react-observer-key'
export FLOW_RUNTIME_API_KEY='ci-flow-knowledge-base-react-runtime-key'
export FLOW_ORGANIZATION='CI Knowledge Base React Organization'
export FLOW_PROJECT='CI Knowledge Base React Project'
export FLOW_ASSISTANT='CI React Knowledge Assistant'
export FLOW_KNOWLEDGE='CI React Knowledge Base'
export FLOW_EXPECTED_KNOWLEDGE='2'

register_flow_cleanup cleanup_knowledge_base_fixture
cleanup_knowledge_base_fixture
seed_project_fixture
seed_project_api_key_fixture
seed_project_api_key_fixture observer_client "$FLOW_OBSERVER_API_KEY_ID" \
  'CI knowledge base observer key' "$FLOW_OBSERVER_API_KEY"
seed_project_api_key_fixture runtime_invoker "$FLOW_RUNTIME_API_KEY_ID" \
  'CI knowledge base runtime-only key' "$FLOW_RUNTIME_API_KEY"

run_flow_process timeout 60s node "$script_directory/knowledge-base-lifecycle.js"
verify_knowledge_base_fixture
