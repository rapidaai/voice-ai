#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

export FLOW_FIXTURE_ID='8101002'
export FLOW_PROJECT_ID='8102002'
export FLOW_VAULT_ID='8103002'
export FLOW_MOCK_PORT='18162'
FLOW_MOCK_HOST=${FLOW_MOCK_HOST:-$(hostname -i | awk '{print $1}')}
FLOW_MOCK_AUTHORITY=$(format_flow_ari_host "$FLOW_MOCK_HOST")
export FLOW_MOCK_URL="http://$FLOW_MOCK_AUTHORITY:$FLOW_MOCK_PORT/v1"
export FLOW_EMAIL='ci-flow-project-key-invoke-react@example.invalid'
export FLOW_TOKEN='ci-flow-project-key-invoke-react-token'
export FLOW_ORGANIZATION='CI Project Key Invoke React Organization'
export FLOW_PROJECT='CI Project Key Invoke React Project'
export FLOW_ENDPOINT='CI Runtime Key Endpoint'
export FLOW_API_KEY_NAME='CI Runtime Invoker Key'
export FLOW_OBSERVER_API_KEY_NAME='CI Audit Observer Key'

runtime_vault_cache_key="INTERNAL::GetCredential_${FLOW_FIXTURE_ID}__vlt__${FLOW_VAULT_ID}"

seed_runtime_vault_fixture() {
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v project_id="$FLOW_PROJECT_ID" \
    -v vault_id="$FLOW_VAULT_ID" \
    -v mock_url="$FLOW_MOCK_URL" >/dev/null <<'SQL'
INSERT INTO vaults (
  id, organization_id, project_id, provider, name, value, status,
  created_actor_type
) VALUES (
  :'vault_id', :'fixture_id', :'project_id', 'custom-llm:Custom LLM',
  'CI Runtime Invoke Mock Provider',
  json_build_object(
    'api_compatibility', 'openai_chat_completions',
    'base_url', :'mock_url',
    'headers', json_build_object('Authorization', 'Bearer ci-flow-custom-llm')
  ),
  'ACTIVE', 'unknown'
);
SQL

  vault_cache=$(psql -v ON_ERROR_STOP=1 -At -h "${FLOW_POSTGRES_HOST:-postgres}" \
    -U rapida_user -d web_db -v vault_id="$FLOW_VAULT_ID" <<'SQL'
SELECT json_build_object(
  'id', id,
  'name', name,
  'value', value,
  'status', status,
  'provider', provider,
  'organizationId', organization_id
)::text
FROM vaults
WHERE id = :'vault_id';
SQL
)
  redis-cli -h "${FLOW_REDIS_HOST:-redis}" SET \
    "$runtime_vault_cache_key" "$vault_cache" >/dev/null
}

cleanup_integration_audit_fixture() {
  assert_project_fixture_ownership || return
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" \
    -U rapida_user -d integration_db \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v project_id="$FLOW_PROJECT_ID" >/dev/null <<'SQL'
DELETE FROM external_audit_metadata
WHERE external_audit_id IN (
  SELECT id
  FROM external_audits
  WHERE organization_id = :'fixture_id' AND project_id = :'project_id'
);
DELETE FROM external_audits
WHERE organization_id = :'fixture_id' AND project_id = :'project_id';
SQL
}

cleanup() {
  cleanup_status=0
  redis-cli -h "${FLOW_REDIS_HOST:-redis}" DEL \
    "$runtime_vault_cache_key" >/dev/null || cleanup_status=$?
  cleanup_integration_audit_fixture || cleanup_status=$?
  cleanup_endpoint_project_fixture || cleanup_status=$?
  return "$cleanup_status"
}

register_flow_cleanup cleanup
cleanup_endpoint_fixture
cleanup_integration_audit_fixture
seed_project_fixture
seed_runtime_vault_fixture

run_flow_process timeout 60s node "$script_directory/project-api-key-invoke.js"
verify_endpoint_invocation_fixture
