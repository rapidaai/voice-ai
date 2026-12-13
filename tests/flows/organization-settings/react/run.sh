#!/bin/sh
set -eu

readonly flow_email='ci-flow-organization-settings-react@example.invalid'
readonly flow_token='ci-flow-organization-settings-react-token'
readonly flow_updated_contact='ci-flow-organization-settings-react-contact@example.invalid'

export FLOW_FIXTURE_ID='8400201'
export FLOW_PROJECT_ID='8401201'
export FLOW_OTHER_ORGANIZATION_ID='8400202'
export FLOW_EMAIL="$flow_email"
export FLOW_TOKEN="$flow_token"
export FLOW_ORGANIZATION='CI Organization Settings React Organization'
export FLOW_PROJECT='CI Organization Settings React Project'
export FLOW_UPDATED_ORGANIZATION='CI Organization Settings React Updated'
export FLOW_UPDATED_INDUSTRY='technology'
export FLOW_UPDATED_CONTACT="$flow_updated_contact"

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

restore_organization_fixture() {
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v initial_name="$FLOW_ORGANIZATION" \
    -v updated_name="$FLOW_UPDATED_ORGANIZATION" \
    -v initial_contact="$FLOW_EMAIL" \
    -v updated_contact="$FLOW_UPDATED_CONTACT" >/dev/null <<'SQL'
UPDATE organizations
SET name = :'initial_name', contact = :'initial_contact'
WHERE id = :'fixture_id'
  AND name IN (:'initial_name', :'updated_name')
  AND contact IN (:'initial_contact', :'updated_contact');
SQL
}

cleanup_organization_settings_fixture() {
  restore_organization_fixture || return
  cleanup_project_fixture
}

verify_organization_settings_fixture() {
  row=$(psql -v ON_ERROR_STOP=1 -At -F '|' -h "${FLOW_POSTGRES_HOST:-postgres}" \
    -U rapida_user -d web_db \
    -v fixture_id="$FLOW_FIXTURE_ID" <<'SQL'
SELECT name, industry, contact FROM organizations WHERE id = :'fixture_id';
SQL
)
  if [ "$row" != "$FLOW_UPDATED_ORGANIZATION|$FLOW_UPDATED_INDUSTRY|$FLOW_UPDATED_CONTACT" ]; then
    printf 'organization settings persisted "%s", expected updated name, industry, and contact\n' "$row" >&2
    return 1
  fi
}

register_flow_cleanup cleanup_organization_settings_fixture
restore_organization_fixture
seed_project_fixture

run_flow_process timeout 30s node "$script_directory/organization-settings.js"
verify_organization_settings_fixture
