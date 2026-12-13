#!/bin/sh
set -eu

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

export FLOW_FIXTURE_ID='8200102'
export FLOW_PROJECT_ID='8201102'
export FLOW_EMAIL='ci-flow-access-management-react@example.invalid'
export FLOW_TOKEN='ci-flow-access-management-react-token'
export FLOW_ORGANIZATION='CI Access Management React Organization'
export FLOW_PROJECT='CI Access Management React Project'
export FLOW_ROLE_KEY='ci_project_role_reader'
export FLOW_API_KEY_NAME='CI Reduced Role Key'

cleanup() {
  cleanup_status=0
  assert_project_fixture_ownership || return
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" \
    -U rapida_user -d web_db \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v project_id="$FLOW_PROJECT_ID" \
    -v role_key="$FLOW_ROLE_KEY" >/dev/null <<'SQL' || cleanup_status=$?
DELETE FROM project_credentials WHERE project_id = :'project_id';
DELETE FROM role_permissions
WHERE role_definition_id IN (
  SELECT id FROM role_definitions
  WHERE organization_id = :'fixture_id' AND key = :'role_key'
);
DELETE FROM role_definitions
WHERE organization_id = :'fixture_id' AND key = :'role_key';
SQL
  cleanup_project_fixture || cleanup_status=$?
  return "$cleanup_status"
}

verify_access_management_fixture() {
  result=$(psql -v ON_ERROR_STOP=1 -At -F '|' -h "${FLOW_POSTGRES_HOST:-postgres}" \
    -U rapida_user -d web_db \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v project_id="$FLOW_PROJECT_ID" \
    -v role_key="$FLOW_ROLE_KEY" \
    -v api_key_name="$FLOW_API_KEY_NAME" <<'SQL'
SELECT
  (SELECT count(*) FROM role_definitions
   WHERE organization_id = :'fixture_id'
     AND key = :'role_key'
     AND status = 'ARCHIEVE'),
  (SELECT count(*) FROM role_permissions role_permission
   JOIN role_definitions role_definition
     ON role_definition.id = role_permission.role_definition_id
   JOIN permission_definitions permission_definition
     ON permission_definition.id = role_permission.permission_definition_id
   WHERE role_definition.organization_id = :'fixture_id'
     AND role_definition.key = :'role_key'
     AND role_permission.status = 'ARCHIEVE'),
  (SELECT count(*) FROM role_permissions role_permission
   JOIN role_definitions role_definition
     ON role_definition.id = role_permission.role_definition_id
   WHERE role_definition.organization_id = :'fixture_id'
     AND role_definition.key = :'role_key'
     AND role_permission.status = 'ACTIVE'),
  (SELECT count(*) FROM project_credentials
   WHERE project_id = :'project_id'
     AND name = :'api_key_name'
     AND status = 'ARCHIEVE');
SQL
)
  if [ "$result" != '1|2|0|1' ]; then
    printf 'unexpected access-management persistence state: %s\n' "$result" >&2
    return 1
  fi
}

register_flow_cleanup cleanup
cleanup
seed_project_fixture

run_flow_process timeout 45s node "$script_directory/access-management-roles.js"
verify_access_management_fixture
