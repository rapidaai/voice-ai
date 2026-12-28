#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

export FLOW_FIXTURE_ID='8100302'
export FLOW_PROJECT_ID='8101302'
export FLOW_EMAIL='ci-flow-create-vault-react@example.invalid'
export FLOW_TOKEN='ci-flow-create-vault-react-token'
export FLOW_API_KEY='ci-flow-create-vault-react-api-key'
export FLOW_OBSERVER_API_KEY_ID='8103302'
export FLOW_OBSERVER_API_KEY='ci-flow-create-vault-react-observer-key'
export FLOW_ORGANIZATION='CI Create Vault React Organization'
export FLOW_PROJECT='CI Create Vault React Project'
export FLOW_VAULT_NAME='CI React SDK OpenAI Key'

register_flow_cleanup cleanup_project_fixture
seed_project_fixture
seed_project_api_key_fixture
seed_project_api_key_fixture observer_client "$FLOW_OBSERVER_API_KEY_ID" \
  'CI vault observer key' "$FLOW_OBSERVER_API_KEY"

run_flow_process timeout 30s node "$script_directory/create-vault.js"
verify_vault_creation_fixture
