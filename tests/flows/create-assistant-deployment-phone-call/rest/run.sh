#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

export FLOW_FIXTURE_ID='8100403'
export FLOW_PROJECT_ID='8101403'
export FLOW_VAULT_ID='8102403'
export FLOW_OBSERVER_API_KEY_ID='8103403'
export FLOW_ARI_PORT='18103'
FLOW_ARI_HOST=${FLOW_ARI_HOST:-$(hostname -i | awk '{print $1}')}
FLOW_ARI_AUTHORITY=$(format_flow_ari_host "$FLOW_ARI_HOST")
export FLOW_ARI_URL="http://$FLOW_ARI_AUTHORITY:$FLOW_ARI_PORT"
export FLOW_EMAIL='ci-flow-phone-call-rest@example.invalid'
export FLOW_TOKEN='ci-flow-phone-call-rest-token'
export FLOW_API_KEY='ci-flow-phone-call-rest-api-key'
export FLOW_OBSERVER_API_KEY='ci-flow-phone-call-rest-observer-key'
export FLOW_ORGANIZATION='CI Phone Call REST Organization'
export FLOW_PROJECT='CI Phone Call REST Project'
export FLOW_ASSISTANT='CI REST Phone Assistant'
export FLOW_FROM_NUMBER='ci-rest-caller'
export FLOW_TO_NUMBER='ci-rest-destination'
export FLOW_EXPECTED_INACTIVE_PHONE_DEPLOYMENTS='0'
export FLOW_EXPECTED_CONVERSATION_METRICS='0'
export FLOW_EXPECTED_CONVERSATIONS='6'
export FLOW_EXPECTED_CALL_CONTEXTS='6'

assistant_endpoint=${ASSISTANT_API_REST_ENDPOINT:-http://assistant-api:9007}
temporary_directory=''

cleanup() {
  cleanup_status=0
  if [ -n "$flow_process_id" ]; then
    kill "$flow_process_id" 2>/dev/null || true
    wait "$flow_process_id" 2>/dev/null || true
    flow_process_id=''
  fi
  cleanup_project_fixture || cleanup_status=$?
  if [ -n "$temporary_directory" ]; then
    rm -rf "$temporary_directory" || cleanup_status=$?
  fi
  return "$cleanup_status"
}

register_flow_cleanup cleanup
temporary_directory=$(mktemp -d)

request() {
  request_auth_mode=$1
  method=$2
  path=$3
  body=$4
  response_file=$5
  set -- --header 'Content-Type: application/json'
  if [ "$request_auth_mode" = 'project-api-key' ]; then
    set -- "$@" --header "x-api-key: $FLOW_API_KEY"
  elif [ "$request_auth_mode" = 'observer-api-key' ]; then
    set -- "$@" --header "x-api-key: $FLOW_OBSERVER_API_KEY"
  else
    set -- "$@" \
      --header "authorization: $FLOW_TOKEN" \
      --header "x-auth-id: $FLOW_FIXTURE_ID" \
      --header "x-project-id: $FLOW_PROJECT_ID"
  fi
  status=$(curl --silent --show-error --connect-timeout 2 --max-time 30 \
    --output "$response_file" --write-out '%{http_code}' \
    --request "$method" \
    "$@" \
    --data "$body" "$assistant_endpoint$path")
  if [ "$status" != '200' ]; then
    printf '%s returned HTTP %s: ' "$path" "$status" >&2
    cat "$response_file" >&2
    return 1
  fi
  jq -e '.code == 200 and .success == true' "$response_file" >/dev/null
}

expect_observer_denied() {
  denied_method=$1
  denied_path=$2
  denied_body=$3
  denied_response_file=$4
  denied_status=$(curl --silent --show-error --connect-timeout 2 --max-time 30 \
    --output "$denied_response_file" --write-out '%{http_code}' \
    --request "$denied_method" \
    --header 'Content-Type: application/json' \
    --header "x-api-key: $FLOW_OBSERVER_API_KEY" \
    --data "$denied_body" "$assistant_endpoint$denied_path")
  if [ "$denied_status" != '403' ]; then
    printf '%s returned HTTP %s, expected 403: ' "$denied_path" "$denied_status" >&2
    cat "$denied_response_file" >&2
    return 1
  fi
  jq -e '.error == "Access denied"' "$denied_response_file" >/dev/null
}

run_flow() {
  auth_mode=$1
  auth_name=$2
  file_suffix=$3

  assistant_response="$temporary_directory/assistant-$file_suffix.json"
  assistant_body=$(jq -n --arg name "$FLOW_ASSISTANT $auth_name" '{
  name: $name,
  description: "Created by the CI REST phone flow",
  visibility: "private",
  language: "english",
  assistantProvider: {
    model: {modelProviderName: "openai"}
  }
}')
  request "$auth_mode" POST '/v1/assistant/create-assistant' "$assistant_body" "$assistant_response"
  assistant_id=$(jq -er '.data.id' "$assistant_response")

  deployment_response="$temporary_directory/deployment-$file_suffix.json"
  deployment_body=$(jq -n \
  --arg assistant_id "$assistant_id" \
  --arg vault_id "$FLOW_VAULT_ID" '{
    assistantId: $assistant_id,
    greeting: "Hello from the CI phone flow",
    idealTimeout: 30,
    idealTimeoutBackoff: 2,
    maxSessionDuration: 180,
    phoneProviderName: "asterisk",
    phoneOptions: [{key: "rapida.credential_id", value: $vault_id}]
  }')
  deployment_denied_response="$temporary_directory/deployment-denied-$file_suffix.json"
  expect_observer_denied POST '/v1/assistant-deployment/create-phone-deployment' \
    "$deployment_body" "$deployment_denied_response"
  request "$auth_mode" POST '/v1/assistant-deployment/create-phone-deployment' "$deployment_body" "$deployment_response"
  jq -e --arg assistant_id "$assistant_id" '.data.assistantId == $assistant_id and .data.phoneProviderName == "asterisk"' \
    "$deployment_response" >/dev/null

  deployment_detail_response="$temporary_directory/deployment-detail-$file_suffix.json"
  request "$auth_mode" GET "/v1/assistant-deployment/get-phone-deployment/$assistant_id" '{}' "$deployment_detail_response"
  jq -e --arg assistant_id "$assistant_id" \
    '.data.assistantId == $assistant_id and .data.phoneProviderName == "asterisk" and .data.status == "ACTIVE"' \
    "$deployment_detail_response" >/dev/null

  deployment_list_response="$temporary_directory/deployment-list-$file_suffix.json"
  request "$auth_mode" GET "/v1/assistant-deployment/get-all-phone-deployment/$assistant_id?page=1&pageSize=20" '{}' "$deployment_list_response"
  jq -e --arg assistant_id "$assistant_id" \
    '.paginated.totalItem == 1 and (.data | length) == 1 and .data[0].assistantId == $assistant_id and .data[0].status == "ACTIVE"' \
    "$deployment_list_response" >/dev/null

  observer_detail_response="$temporary_directory/observer-detail-$file_suffix.json"
  request observer-api-key GET "/v1/assistant-deployment/get-phone-deployment/$assistant_id" '{}' "$observer_detail_response"
  jq -e --arg assistant_id "$assistant_id" '.data.assistantId == $assistant_id' \
    "$observer_detail_response" >/dev/null

  observer_list_response="$temporary_directory/observer-list-$file_suffix.json"
  request observer-api-key GET "/v1/assistant-deployment/get-all-phone-deployment/$assistant_id?page=1&pageSize=20" '{}' "$observer_list_response"
  jq -e '.paginated.totalItem == 1 and (.data | length) == 1' \
    "$observer_list_response" >/dev/null

  call_response="$temporary_directory/call-$file_suffix.json"
  call_body=$(jq -n \
  --arg assistant_id "$assistant_id" \
  --arg from_number "$FLOW_FROM_NUMBER" \
  --arg to_number "$FLOW_TO_NUMBER" '{
    assistant: {assistantId: $assistant_id, version: "latest"},
    fromNumber: $from_number,
    toNumber: $to_number
  }')
  call_denied_response="$temporary_directory/call-denied-$file_suffix.json"
  expect_observer_denied POST '/v1/talk/create-phone-call' \
    "$call_body" "$call_denied_response"
  request "$auth_mode" POST '/v1/talk/create-phone-call' "$call_body" "$call_response"
  jq -e '.data.id | length > 0' "$call_response" >/dev/null

  bulk_call_response="$temporary_directory/bulk-call-$file_suffix.json"
  bulk_call_body=$(jq -n --argjson phone_call "$call_body" '{
    phoneCalls: [$phone_call, $phone_call]
  }')
  bulk_call_denied_response="$temporary_directory/bulk-call-denied-$file_suffix.json"
  expect_observer_denied POST '/v1/talk/create-bulk-phone-call' \
    "$bulk_call_body" "$bulk_call_denied_response"
  request "$auth_mode" POST '/v1/talk/create-bulk-phone-call' \
    "$bulk_call_body" "$bulk_call_response"
  jq -e '(.data | length) == 2 and all(.data[]; (.id | length) > 0)' \
    "$bulk_call_response" >/dev/null

  printf 'REST phone deployment read lifecycle passed with %s\n' "$auth_name"
}

seed_project_fixture
seed_project_api_key_fixture
seed_project_api_key_fixture observer_client "$FLOW_OBSERVER_API_KEY_ID" \
  'CI phone flow observer key' "$FLOW_OBSERVER_API_KEY"
seed_asterisk_vault_fixture
start_flow_process node "$script_directory/../mock-ari-server.js" "$FLOW_ARI_PORT"
sleep 1

run_flow personal-access-token 'personal access token' pat
run_flow project-api-key 'project API key' api-key

verify_assistant_phone_call_fixture
