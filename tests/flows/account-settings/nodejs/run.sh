#!/bin/sh
set -eu

readonly flow_email='ci-flow-account-settings-nodejs@example.invalid'
readonly flow_token='ci-flow-account-settings-nodejs-token'

export FLOW_FIXTURE_ID='8400102'
export FLOW_PROJECT_ID='8401102'
export FLOW_EMAIL="$flow_email"
export FLOW_TOKEN="$flow_token"
export FLOW_ORGANIZATION='CI Account Settings Node Organization'
export FLOW_PROJECT='CI Account Settings Node Project'
export FLOW_UPDATED_NAME='CI Account Settings Node Updated'

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

verify_account_settings_fixture() {
  persisted_name=$(psql -v ON_ERROR_STOP=1 -At -h "${FLOW_POSTGRES_HOST:-postgres}" \
    -U rapida_user -d web_db \
    -v fixture_id="$FLOW_FIXTURE_ID" <<'SQL'
SELECT name FROM user_auths WHERE id = :'fixture_id';
SQL
)
  if [ "$persisted_name" != "$FLOW_UPDATED_NAME" ]; then
    printf 'account settings persisted name "%s", expected "%s"\n' \
      "$persisted_name" "$FLOW_UPDATED_NAME" >&2
    return 1
  fi
}

register_flow_cleanup cleanup_project_fixture
seed_project_fixture

run_flow_process timeout 30s node "$script_directory/account-settings.js"
verify_account_settings_fixture
