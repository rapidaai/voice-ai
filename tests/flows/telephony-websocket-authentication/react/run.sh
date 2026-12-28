#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

export FLOW_FIXTURE_ID='8900102'
export FLOW_PROJECT_ID='8901102'
export FLOW_VAULT_ID='8902102'
export FLOW_OBSERVER_API_KEY_ID='8903102'
export FLOW_EMAIL='ci-flow-telephony-websocket-react@example.invalid'
export FLOW_TOKEN='ci-flow-telephony-websocket-react-token'
export FLOW_API_KEY='ci-flow-telephony-websocket-react-api-key'
export FLOW_OBSERVER_API_KEY='ci-flow-telephony-websocket-react-observer-key'
export FLOW_ORGANIZATION='CI Telephony WebSocket Organization'
export FLOW_PROJECT='CI Telephony WebSocket Project'
export FLOW_ASSISTANT='CI Telephony WebSocket Assistant'
export FLOW_ARI_URL='http://127.0.0.1:1'
export FLOW_CALLER_NUMBER='ci-websocket-caller'
export FLOW_DIALED_NUMBER='ci-websocket-destination'
export FLOW_CHANNEL_ID='ci-websocket-channel'

verify_telephony_websocket_authentication_fixture() {
  fixture_counts=$(psql -v ON_ERROR_STOP=1 -At -h "${FLOW_POSTGRES_HOST:-postgres}" \
    -U rapida_user -d assistant_db \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v project_id="$FLOW_PROJECT_ID" \
    -v caller_number="$FLOW_CALLER_NUMBER" \
    -v dialed_number="$FLOW_DIALED_NUMBER" \
    -v channel_id="$FLOW_CHANNEL_ID" <<'SQL'
SELECT
  (SELECT count(*) FROM assistants
   WHERE organization_id = :'fixture_id' AND project_id = :'project_id'),
  (SELECT count(*) FROM assistant_phone_deployments deployment
   JOIN assistants assistant ON assistant.id = deployment.assistant_id
   WHERE assistant.organization_id = :'fixture_id'
     AND assistant.project_id = :'project_id'
     AND deployment.telephony_provider = 'asterisk'
     AND deployment.status = 'ACTIVE'),
  (SELECT count(*) FROM assistant_conversations
   WHERE organization_id = :'fixture_id'
     AND project_id = :'project_id'
     AND source = 'phone-call'
     AND direction = 'inbound'),
  (SELECT count(*) FROM call_contexts
   WHERE organization_id = :'fixture_id'
     AND project_id = :'project_id'
     AND provider = 'asterisk'
     AND direction = 'inbound'
     AND caller_number = :'caller_number'
     AND from_number = :'dialed_number'
     AND channel_uuid = :'channel_id'
     AND status = 'claimed'
     AND call_status = 'ringing'
     AND auth_principal -> 'subject' ->> 'type' = 'project'
     AND auth_principal -> 'tenant' ->> 'organizationId' = :'fixture_id'
     AND auth_principal -> 'tenant' ->> 'projectId' = :'project_id'
     AND auth_principal -> 'proof' ->> 'audience' = 'management'
     AND auth_principal -> 'authorities' ? 'project.runtime.invoke');
SQL
)
  if [ "$fixture_counts" != '1|1|1|1' ]; then
    printf 'unexpected telephony WebSocket fixture counts: %s\n' "$fixture_counts" >&2
    return 1
  fi
}

register_flow_cleanup cleanup_project_fixture
seed_project_fixture
seed_project_api_key_fixture
seed_project_api_key_fixture observer_client "$FLOW_OBSERVER_API_KEY_ID" \
  'CI telephony WebSocket observer key' "$FLOW_OBSERVER_API_KEY"
seed_asterisk_vault_fixture

run_flow_process timeout 45s node "$script_directory/telephony-websocket-authentication.js"
verify_telephony_websocket_authentication_fixture
