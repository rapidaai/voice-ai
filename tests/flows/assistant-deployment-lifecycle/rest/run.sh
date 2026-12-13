#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

export FLOW_FIXTURE_ID='8300103'
export FLOW_PROJECT_ID='8301103'
export FLOW_OBSERVER_API_KEY_ID='8303103'
export FLOW_EMAIL='ci-flow-deployment-lifecycle-rest@example.invalid'
export FLOW_TOKEN='ci-flow-deployment-lifecycle-rest-token'
export FLOW_API_KEY='ci-flow-deployment-lifecycle-rest-api-key'
export FLOW_OBSERVER_API_KEY='ci-flow-deployment-lifecycle-rest-observer-key'
export FLOW_ORGANIZATION='CI Deployment Lifecycle REST Organization'
export FLOW_PROJECT='CI Deployment Lifecycle REST Project'
export FLOW_ASSISTANT='CI REST Deployment Assistant'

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

request_success() {
  success_auth_mode=$1
  success_method=$2
  success_path=$3
  success_body=$4
  success_response_file=$5
  set -- --header 'Content-Type: application/json'
  if [ "$success_auth_mode" = 'project-api-key' ]; then
    set -- "$@" --header "x-api-key: $FLOW_API_KEY"
  elif [ "$success_auth_mode" = 'observer-api-key' ]; then
    set -- "$@" --header "x-api-key: $FLOW_OBSERVER_API_KEY"
  else
    set -- "$@" \
      --header "authorization: $FLOW_TOKEN" \
      --header "x-auth-id: $FLOW_FIXTURE_ID" \
      --header "x-project-id: $FLOW_PROJECT_ID"
  fi
  success_status=$(curl --silent --show-error --connect-timeout 2 --max-time 30 \
    --output "$success_response_file" --write-out '%{http_code}' \
    --request "$success_method" \
    "$@" \
    --data "$success_body" "$assistant_endpoint$success_path")
  if [ "$success_status" != '200' ]; then
    printf '%s returned HTTP %s: ' "$success_path" "$success_status" >&2
    cat "$success_response_file" >&2
    return 1
  fi
  jq -e '.code == 200 and .success == true' "$success_response_file" >/dev/null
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

deployment_body() {
  body_type=$1
  body_assistant_id=$2
  jq -n \
    --arg type "$body_type" \
    --arg assistant_id "$body_assistant_id" '
      {
        assistantId: $assistant_id,
        greeting: ("Hello from the CI " + $type + " deployment"),
        idealTimeout: 30,
        idealTimeoutBackoff: 2,
        maxSessionDuration: 180
      }
      + if $type == "webplugin" then
          {suggestion: ["Ask about account status"]}
        elif $type == "whatsapp" then
          {
            whatsappProviderName: "ci-whatsapp",
            whatsappOptions: [{key: "ci.option", value: "ci-value"}]
          }
        else
          {}
        end'
}

run_deployment() {
  deployment_auth_mode=$1
  deployment_assistant_id=$2
  deployment_type=$3
  deployment_suffix=$4
  deployment_request_body=$(deployment_body "$deployment_type" "$deployment_assistant_id")
  deployment_create_path="/v1/assistant-deployment/create-$deployment_type-deployment"
  deployment_get_path="/v1/assistant-deployment/get-$deployment_type-deployment/$deployment_assistant_id"
  deployment_list_path="/v1/assistant-deployment/get-all-$deployment_type-deployment/$deployment_assistant_id?page=1&pageSize=20"

  deployment_denied_response="$temporary_directory/$deployment_type-denied-$deployment_suffix.json"
  expect_observer_denied POST "$deployment_create_path" "$deployment_request_body" "$deployment_denied_response"

  deployment_create_response="$temporary_directory/$deployment_type-create-$deployment_suffix.json"
  request_success "$deployment_auth_mode" POST "$deployment_create_path" "$deployment_request_body" "$deployment_create_response"
  deployment_id=$(jq -er '.data.id' "$deployment_create_response")
  jq -e --arg assistant_id "$deployment_assistant_id" \
    '.data.assistantId == $assistant_id and .data.status == "ACTIVE"' \
    "$deployment_create_response" >/dev/null
  if [ "$deployment_type" = 'whatsapp' ]; then
    jq -e '.data.whatsappProviderName == "ci-whatsapp"' "$deployment_create_response" >/dev/null
  fi

  for deployment_reader in "$deployment_auth_mode" observer-api-key; do
    deployment_reader_name=$(printf '%s' "$deployment_reader" | tr -c '[:alnum:]' '-')
    deployment_get_response="$temporary_directory/$deployment_type-get-$deployment_suffix-$deployment_reader_name.json"
    request_success "$deployment_reader" GET "$deployment_get_path" '{}' "$deployment_get_response"
    jq -e --arg assistant_id "$deployment_assistant_id" --arg deployment_id "$deployment_id" \
      '.data.id == $deployment_id and .data.assistantId == $assistant_id and .data.status == "ACTIVE"' \
      "$deployment_get_response" >/dev/null
    if [ "$deployment_type" = 'whatsapp' ]; then
      jq -e '
        (.data.whatsappOptions | length) == 1
        and .data.whatsappOptions[0].key == "ci.option"
        and .data.whatsappOptions[0].value == "ci-value"' \
        "$deployment_get_response" >/dev/null
    fi

    deployment_list_response="$temporary_directory/$deployment_type-list-$deployment_suffix-$deployment_reader_name.json"
    request_success "$deployment_reader" GET "$deployment_list_path" '{}' "$deployment_list_response"
    jq -e --arg deployment_id "$deployment_id" \
      '.paginated.totalItem == 1 and (.data | length) == 1 and .data[0].id == $deployment_id and .data[0].status == "ACTIVE"' \
      "$deployment_list_response" >/dev/null
    if [ "$deployment_type" = 'whatsapp' ]; then
      jq -e '
        (.data[0].whatsappOptions | length) == 1
        and .data[0].whatsappOptions[0].key == "ci.option"
        and .data[0].whatsappOptions[0].value == "ci-value"' \
        "$deployment_list_response" >/dev/null
    fi
  done
}

run_flow() {
  flow_auth_mode=$1
  flow_auth_name=$2
  flow_suffix=$3

  assistant_response="$temporary_directory/assistant-$flow_suffix.json"
  assistant_body=$(jq -n --arg name "$FLOW_ASSISTANT $flow_auth_name" '{
    name: $name,
    description: "Created by the CI REST deployment lifecycle flow",
    visibility: "private",
    language: "english",
    assistantProvider: {model: {modelProviderName: "openai"}}
  }')
  request_success "$flow_auth_mode" POST '/v1/assistant/create-assistant' "$assistant_body" "$assistant_response"
  assistant_id=$(jq -er '.data.id' "$assistant_response")

  for flow_deployment_type in api debugger webplugin whatsapp; do
    run_deployment "$flow_auth_mode" "$assistant_id" "$flow_deployment_type" "$flow_suffix"
  done

  printf 'REST deployment read lifecycle passed with %s\n' "$flow_auth_name"
}

seed_project_fixture
seed_project_api_key_fixture
seed_project_api_key_fixture observer_client "$FLOW_OBSERVER_API_KEY_ID" \
  'CI deployment observer key' "$FLOW_OBSERVER_API_KEY"

run_flow personal-access-token 'personal access token' pat
run_flow project-api-key 'project API key' api-key

verify_assistant_deployment_lifecycle_fixture
