#!/bin/sh
set -eu

readonly flow_email='ci-flow-account-settings-react@example.invalid'
readonly flow_token='ci-flow-account-settings-react-token'
readonly flow_old_password='ci-flow-account-settings-old-password'
readonly flow_new_password='ci-flow-account-settings-new-password'

export FLOW_FIXTURE_ID='8400101'
export FLOW_PROJECT_ID='8401101'
export FLOW_EMAIL="$flow_email"
export FLOW_TOKEN="$flow_token"
export FLOW_ORGANIZATION='CI Account Settings React Organization'
export FLOW_PROJECT='CI Account Settings React Project'
export FLOW_UPDATED_NAME='CI Account Settings React Updated'
export FLOW_OLD_PASSWORD="$flow_old_password"
export FLOW_NEW_PASSWORD="$flow_new_password"

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

verify_account_settings_fixture() {
  row=$(psql -v ON_ERROR_STOP=1 -At -F '|' -h "${FLOW_POSTGRES_HOST:-postgres}" \
    -U rapida_user -d web_db \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v expected_name="$FLOW_UPDATED_NAME" \
    -v expected_password="$FLOW_NEW_PASSWORD" <<'SQL'
SELECT name, password = md5(:'expected_password')
FROM user_auths
WHERE id = :'fixture_id';
SQL
)
  if [ "$row" != "$FLOW_UPDATED_NAME|t" ]; then
    printf 'account settings persisted "%s", expected updated name and password\n' "$row" >&2
    return 1
  fi
}

register_flow_cleanup cleanup_project_fixture
seed_project_fixture

psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
  -v fixture_id="$FLOW_FIXTURE_ID" \
  -v old_password="$FLOW_OLD_PASSWORD" >/dev/null <<'SQL'
UPDATE user_auths SET password = md5(:'old_password') WHERE id = :'fixture_id';
SQL

run_flow_process timeout 30s node "$script_directory/account-settings.js"
verify_account_settings_fixture
