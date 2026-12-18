#!/bin/sh
set -eu

readonly flow_member_email='ci-flow-organization-membership-react-member@example.invalid'
readonly flow_other_user_id='8500191'

export FLOW_FIXTURE_ID='8500101'
export FLOW_PROJECT_ID='8501101'
export FLOW_EMAIL='ci-flow-organization-membership-react@example.invalid'
export FLOW_TOKEN='ci-flow-organization-membership-react-token'
export FLOW_ORGANIZATION='CI Organization Membership React Organization'
export FLOW_PROJECT='CI Organization Membership React Project'
export FLOW_MEMBER_EMAIL="$flow_member_email"
export FLOW_OTHER_USER_ID="$flow_other_user_id"
export FLOW_RESTRICTED_USER_ID='8500192'
export FLOW_RESTRICTED_EMAIL='ci-flow-organization-membership-react-restricted@example.invalid'
export FLOW_RESTRICTED_TOKEN='ci-flow-organization-membership-react-restricted-token'

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

cleanup_organization_membership_fixture() {
  cleanup_status=0
  cleanup_project_fixture || cleanup_status=$?
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v member_email="$FLOW_MEMBER_EMAIL" \
    -v restricted_id="$FLOW_RESTRICTED_USER_ID" >/dev/null <<'SQL' || cleanup_status=$?
DELETE FROM user_auth_tokens WHERE user_auth_id = :'restricted_id';
DELETE FROM user_project_roles WHERE user_auth_id = :'restricted_id';
DELETE FROM user_organization_roles WHERE user_auth_id = :'restricted_id';
DELETE FROM user_auth_tokens
WHERE user_auth_id IN (
  SELECT id FROM user_auths
  WHERE email = :'member_email' AND id <> :'fixture_id'
);
DELETE FROM user_auths
WHERE email = :'member_email' AND id <> :'fixture_id';
DELETE FROM user_auths WHERE id = :'restricted_id';
SQL
  return "$cleanup_status"
}

verify_organization_membership_fixture() {
  row=$(psql -v ON_ERROR_STOP=1 -At -F '|' -h "${FLOW_POSTGRES_HOST:-postgres}" \
    -U rapida_user -d web_db \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v project_id="$FLOW_PROJECT_ID" \
    -v member_email="$FLOW_MEMBER_EMAIL" <<'SQL'
SELECT
  user_auths.status,
  COALESCE((
    SELECT string_agg(role_definition_id::text || ':' || status, ',' ORDER BY role_definition_id)
    FROM user_organization_roles
    WHERE user_auth_id = user_auths.id AND organization_id = :'fixture_id'
  ), ''),
  COALESCE((
    SELECT string_agg(role_definition_id::text || ':' || status, ',' ORDER BY role_definition_id)
    FROM user_project_roles
    WHERE user_auth_id = user_auths.id AND project_id = :'project_id'
  ), '')
FROM user_auths
WHERE email = :'member_email' AND id <> :'fixture_id';
SQL
)
  if [ "$row" != 'ARCHIEVE|102:ARCHIEVE,108:ARCHIEVE|112:ARCHIEVE' ]; then
    printf 'organization membership persisted "%s", expected archived member with archived roles\n' "$row" >&2
    return 1
  fi
}

register_flow_cleanup cleanup_organization_membership_fixture
cleanup_organization_membership_fixture
seed_project_fixture
psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
  -v restricted_id="$FLOW_RESTRICTED_USER_ID" \
  -v restricted_email="$FLOW_RESTRICTED_EMAIL" \
  -v restricted_token="$FLOW_RESTRICTED_TOKEN" \
  -v fixture_id="$FLOW_FIXTURE_ID" \
  -v project_id="$FLOW_PROJECT_ID" >/dev/null <<'SQL'
INSERT INTO user_auths (
  id, name, email, password, status, source, created_actor_type
) VALUES (
  :'restricted_id', 'CI Restricted Organization Member', :'restricted_email',
  'unused', 'ACTIVE', 'direct', 'unknown'
);
INSERT INTO user_auth_tokens (
  id, user_auth_id, token_type, token, expire_at, status, created_actor_type
) VALUES (
  :'restricted_id', :'restricted_id', 'auth-token', :'restricted_token',
  now() + interval '1 hour', 'ACTIVE', 'unknown'
);
INSERT INTO user_organization_roles (
  id, user_auth_id, organization_id, role_definition_id, role_scope_type,
  role_subject_type, status, created_actor_type
) VALUES (
  :'restricted_id', :'restricted_id', :'fixture_id', 108, 'ORGANIZATION',
  'USER', 'ACTIVE', 'unknown'
);
INSERT INTO user_project_roles (
  id, project_id, user_auth_id, role_definition_id, role_scope_type,
  role_subject_type, status, created_actor_type
) VALUES (
  :'restricted_id', :'project_id', :'restricted_id', 112, 'PROJECT',
  'USER', 'ACTIVE', 'unknown'
);
SQL

run_flow_process timeout 30s node "$script_directory/organization-membership.js"
verify_organization_membership_fixture
