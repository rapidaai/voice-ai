#!/bin/sh
set -eu

readonly flow_owner_id='8100602'
readonly flow_member_id='8100603'
readonly flow_organization='CI React Project Lifecycle Organization'
readonly flow_project='CI React Project Lifecycle'
readonly flow_updated_project='CI React Project Lifecycle Updated'
readonly flow_owner_email='ci-flow-project-owner-react@example.invalid'
readonly flow_member_email='ci-flow-project-member-react@example.invalid'
script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"

assert_cleanup_records_owned() {
  unexpected_records=$(psql -v ON_ERROR_STOP=1 -At -h "${FLOW_POSTGRES_HOST:-postgres}" \
    -U rapida_user -d web_db \
    -v owner_id="$flow_owner_id" \
    -v member_id="$flow_member_id" \
    -v organization="$flow_organization" \
    -v owner_email="$flow_owner_email" \
    -v member_email="$flow_member_email" <<'SQL'
SELECT count(*) FROM (
  SELECT id FROM user_auths
  WHERE id = :'owner_id' AND email IS DISTINCT FROM :'owner_email'
  UNION ALL
  SELECT id FROM user_auths
  WHERE id = :'member_id' AND email IS DISTINCT FROM :'member_email'
  UNION ALL
  SELECT id FROM organizations
  WHERE name = :'organization'
    AND (id IS DISTINCT FROM :'owner_id'
      OR description IS DISTINCT FROM 'CI React project lifecycle fixture'
      OR contact IS DISTINCT FROM :'owner_email')
) AS unexpected;
SQL
)
  if [ "$unexpected_records" != '0' ]; then
    printf 'refusing to clean records not owned by the project lifecycle fixture\n' >&2
    return 1
  fi
}

cleanup_records() {
  assert_cleanup_records_owned || return
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
    -v owner_id="$flow_owner_id" \
    -v member_id="$flow_member_id" \
    -v organization="$flow_organization" >/dev/null <<'SQL'
CREATE TEMP TABLE flow_users AS
SELECT id FROM user_auths WHERE id IN (:'owner_id', :'member_id');

CREATE TEMP TABLE flow_organizations AS
SELECT id FROM organizations WHERE name = :'organization';

CREATE TEMP TABLE flow_projects AS
SELECT id FROM projects
WHERE organization_id IN (SELECT id FROM flow_organizations);

DELETE FROM project_credentials
WHERE project_id IN (SELECT id FROM flow_projects);
DELETE FROM user_project_roles
WHERE user_auth_id IN (SELECT id FROM flow_users)
   OR project_id IN (SELECT id FROM flow_projects);
DELETE FROM projects WHERE id IN (SELECT id FROM flow_projects);
DELETE FROM user_organization_roles
WHERE user_auth_id IN (SELECT id FROM flow_users)
   OR organization_id IN (SELECT id FROM flow_organizations);
DELETE FROM organization_credentials
WHERE organization_id IN (SELECT id FROM flow_organizations);
DELETE FROM organizations WHERE id IN (SELECT id FROM flow_organizations);
DELETE FROM user_feature_permissions
WHERE user_auth_id IN (SELECT id FROM flow_users);
DELETE FROM user_auth_tokens WHERE user_auth_id IN (SELECT id FROM flow_users);
DELETE FROM user_socials WHERE user_auth_id IN (SELECT id FROM flow_users);
DELETE FROM user_roles WHERE user_auth_id IN (SELECT id FROM flow_users);
DELETE FROM user_auths WHERE id IN (SELECT id FROM flow_users);
SQL
}

seed() {
  cleanup_records

  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
    -v owner_id="$flow_owner_id" \
    -v member_id="$flow_member_id" \
    -v organization="$flow_organization" \
    -v owner_email="$flow_owner_email" \
    -v member_email="$flow_member_email" \
    -v token="$FLOW_TOKEN" \
    -v member_token="$FLOW_MEMBER_TOKEN" >/dev/null <<'SQL'
INSERT INTO organizations (
  id, name, description, size, industry, contact, status, created_actor_type
) VALUES (
  :'owner_id', :'organization', 'CI React project lifecycle fixture', '1',
  'software', :'owner_email', 'ACTIVE', 'unknown'
);
INSERT INTO user_auths (
  id, name, email, password, status, source, created_actor_type
) VALUES
  (:'owner_id', 'CI Project Owner', :'owner_email', 'unused', 'ACTIVE', 'direct', 'unknown'),
  (:'member_id', 'CI Project Member', :'member_email', 'unused', 'ACTIVE', 'direct', 'unknown');
INSERT INTO user_auth_tokens (
  id, user_auth_id, token_type, token, expire_at, status, created_actor_type
) VALUES
(
  :'owner_id', :'owner_id', 'auth-token', :'token', now() + interval '1 hour',
  'ACTIVE', 'unknown'
),
(
  :'member_id', :'member_id', 'auth-token', :'member_token', now() + interval '1 hour',
  'ACTIVE', 'unknown'
);
INSERT INTO user_organization_roles (
  id, user_auth_id, organization_id, role_definition_id,
  role_scope_type, role_subject_type, status, created_actor_type
) VALUES
  (:'owner_id', :'owner_id', :'owner_id', 101, 'ORGANIZATION', 'USER', 'ACTIVE', 'unknown'),
  (:'member_id', :'member_id', :'owner_id', 108, 'ORGANIZATION', 'USER', 'ACTIVE', 'unknown');
SQL
}

verify() {
  counts=$(psql -v ON_ERROR_STOP=1 -At -F '|' -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
    -v owner_id="$flow_owner_id" \
    -v member_id="$flow_member_id" \
    -v project="$flow_updated_project" <<'SQL'
SELECT
  (SELECT count(*) FROM projects
   WHERE organization_id = :'owner_id'
     AND name = :'project'
     AND description = 'Updated by the CI React project lifecycle flow'
     AND status = 'ARCHIEVE'),
  (SELECT count(*) FROM user_project_roles
   WHERE user_auth_id = :'owner_id'
     AND project_id IN (SELECT id FROM projects WHERE organization_id = :'owner_id')
     AND role_definition_id = 109
     AND role_scope_type = 'PROJECT'
     AND role_subject_type = 'USER'
     AND status = 'ACTIVE'),
  (SELECT count(*) FROM user_project_roles
   WHERE user_auth_id = :'member_id'
     AND project_id IN (SELECT id FROM projects WHERE organization_id = :'owner_id')
     AND role_definition_id = 110
     AND role_scope_type = 'PROJECT'
     AND role_subject_type = 'USER'
     AND status = 'ARCHIEVE');
SQL
)
  if [ "$counts" != '1|1|1' ]; then
    printf 'unexpected project lifecycle counts: %s\n' "$counts" >&2
    return 1
  fi
}

export FLOW_OWNER_ID="$flow_owner_id"
export FLOW_MEMBER_ID="$flow_member_id"
export FLOW_TOKEN='ci-flow-project-lifecycle-react-token'
export FLOW_MEMBER_TOKEN='ci-flow-project-lifecycle-react-member-token'
export FLOW_PROJECT="$flow_project"
export FLOW_UPDATED_PROJECT="$flow_updated_project"
export FLOW_MEMBER_EMAIL="$flow_member_email"

cleanup() {
  cleanup_records
}

register_flow_cleanup cleanup
seed
run_flow_process timeout 30s node "$script_directory/project-lifecycle.js"
verify
