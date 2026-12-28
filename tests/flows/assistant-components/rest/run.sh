#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

export FLOW_FIXTURE_ID='8100803'
export FLOW_PROJECT_ID='8101803'
export FLOW_EMAIL='ci-flow-assistant-components-rest@example.invalid'
export FLOW_TOKEN='ci-flow-assistant-components-rest-token'
export FLOW_API_KEY='ci-flow-assistant-components-rest-api-key'
export FLOW_ORGANIZATION='CI Assistant Components REST Organization'
export FLOW_PROJECT='CI Assistant Components REST Project'
export FLOW_ASSISTANT='CI REST Components Assistant'
export FLOW_EXPECTED_ASSISTANTS='2'
export FLOW_EXPECTED_TOOLS='0'
export FLOW_EXPECTED_CONFIGURATIONS='2'
export FLOW_EXPECTED_CONFIGURATION_TYPES='2'

assistant_endpoint=${ASSISTANT_API_REST_ENDPOINT:-http://assistant-api:9007}
temporary_directory=''

cleanup() {
  cleanup_status=0
  cleanup_project_fixture || cleanup_status=$?
  if [ -n "$temporary_directory" ]; then
    rm -rf "$temporary_directory" || cleanup_status=$?
  fi
  return "$cleanup_status"
}

register_flow_cleanup cleanup
temporary_directory=$(mktemp -d)

request() {
  auth_mode=$1
  method=$2
  path=$3
  body=$4
  response_file=$5
  set -- --header 'Content-Type: application/json'
  if [ "$auth_mode" = 'project-api-key' ]; then
    set -- "$@" --header "x-api-key: $FLOW_API_KEY"
  else
    set -- "$@" \
      --header "authorization: $FLOW_TOKEN" \
      --header "x-auth-id: $FLOW_FIXTURE_ID" \
      --header "x-project-id: $FLOW_PROJECT_ID"
  fi
  status=$(curl --silent --show-error --connect-timeout 2 --max-time 30 \
    --output "$response_file" --write-out '%{http_code}' \
    --request "$method" "$@" --data "$body" "$assistant_endpoint$path")
  if [ "$status" != '200' ]; then
    printf '%s returned HTTP %s: ' "$path" "$status" >&2
    cat "$response_file" >&2
    return 1
  fi
  jq -e '.code == 200 and .success == true' "$response_file" >/dev/null
}

run_flow() {
  auth_mode=$1
  auth_name=$2
  configuration_type=$3
  file_suffix=$4

  assistant_response="$temporary_directory/assistant-$file_suffix.json"
  assistant_body=$(jq -n --arg name "$FLOW_ASSISTANT $auth_name" '{
    name: $name,
    description: "Created by the CI REST component flow",
    visibility: "private",
    language: "english",
    assistantProvider: {model: {modelProviderName: "openai"}}
  }')
  request "$auth_mode" POST '/v1/assistant/create-assistant' \
    "$assistant_body" "$assistant_response"
  assistant_id=$(jq -er '.data.id' "$assistant_response")

  create_response="$temporary_directory/configuration-create-$file_suffix.json"
  create_body=$(jq -n \
    --arg assistant_id "$assistant_id" \
    --arg configuration_type "$configuration_type" '{
      assistantId: $assistant_id,
      configurationType: $configuration_type,
      provider: "ci-provider",
      enabled: true,
      options: [{key: "test.marker", value: ("initial-" + $configuration_type)}]
    }')
  request "$auth_mode" POST '/v1/assistant/configurations' \
    "$create_body" "$create_response"
  configuration_id=$(jq -er --arg assistant_id "$assistant_id" \
    --arg configuration_type "$configuration_type" \
    '.data | select(.assistantId == $assistant_id and .configurationType == $configuration_type and .enabled == true and .status == "ACTIVE") | .id' \
    "$create_response")

  get_response="$temporary_directory/configuration-get-$file_suffix.json"
  request "$auth_mode" GET "/v1/assistant/configurations/$assistant_id/$configuration_id" \
    '{}' "$get_response"
  jq -e --arg configuration_id "$configuration_id" \
    '.data.id == $configuration_id and .data.status == "ACTIVE"' \
    "$get_response" >/dev/null

  list_response="$temporary_directory/configuration-list-$file_suffix.json"
  request "$auth_mode" GET "/v1/assistant/configurations/$assistant_id?page=1&pageSize=20" \
    '{}' "$list_response"
  jq -e --arg configuration_id "$configuration_id" \
    '.paginated.totalItem == 1 and any(.data[]; .id == $configuration_id)' \
    "$list_response" >/dev/null

  update_response="$temporary_directory/configuration-update-$file_suffix.json"
  update_body=$(jq -n --arg configuration_type "$configuration_type" '{
    configurationType: $configuration_type,
    provider: "ci-provider",
    enabled: false,
    options: [{key: "test.marker", value: ("updated-" + $configuration_type)}]
  }')
  request "$auth_mode" PATCH "/v1/assistant/configurations/$assistant_id/$configuration_id" \
    "$update_body" "$update_response"
  jq -e '.data.enabled == false and (.data.options[0].value | startswith("updated-"))' \
    "$update_response" >/dev/null

  delete_response="$temporary_directory/configuration-delete-$file_suffix.json"
  request "$auth_mode" DELETE "/v1/assistant/configurations/$assistant_id/$configuration_id" \
    '{}' "$delete_response"
  jq -e --arg configuration_id "$configuration_id" \
    '.data.id == $configuration_id' "$delete_response" >/dev/null

  deleted_list_response="$temporary_directory/configuration-deleted-list-$file_suffix.json"
  request "$auth_mode" GET "/v1/assistant/configurations/$assistant_id?page=1&pageSize=20" \
    '{}' "$deleted_list_response"
  jq -e '.paginated.totalItem == 0 and (.data | length) == 0' \
    "$deleted_list_response" >/dev/null

  printf 'REST assistant configuration lifecycle passed with %s\n' "$auth_name"
}

seed_project_fixture
seed_project_api_key_fixture

run_flow personal-access-token 'personal access token' authentication pat
run_flow project-api-key 'project API key' webhook api-key
verify_assistant_components_fixture
