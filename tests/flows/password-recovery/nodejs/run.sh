#!/bin/sh
set -eu

readonly flow_initial_password='ci-flow-password-recovery-nodejs-initial-password'
readonly flow_new_password='ci-flow-password-recovery-nodejs-new-password'
readonly flow_unknown_email='ci-flow-password-recovery-nodejs-missing@example.invalid'

export FLOW_FIXTURE_ID='8500302'
export FLOW_PROJECT_ID='8501302'
export FLOW_EMAIL='ci-flow-password-recovery-nodejs@example.invalid'
export FLOW_TOKEN='ci-flow-password-recovery-nodejs-token'
export FLOW_ORGANIZATION='CI Password Recovery Node Organization'
export FLOW_PROJECT='CI Password Recovery Node Project'
export FLOW_INITIAL_PASSWORD="$flow_initial_password"
export FLOW_NEW_PASSWORD="$flow_new_password"
export FLOW_UNKNOWN_EMAIL="$flow_unknown_email"

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

verify_password_recovery_fixture() {
  row=$(psql -v ON_ERROR_STOP=1 -At -F '|' -h "${FLOW_POSTGRES_HOST:-postgres}" \
    -U rapida_user -d web_db \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v email="$FLOW_EMAIL" \
    -v expected_password="$FLOW_NEW_PASSWORD" <<'SQL'
SELECT email = :'email', password = md5(:'expected_password')
FROM user_auths
WHERE id = :'fixture_id';
SQL
)
  if [ "$row" != 't|t' ]; then
    printf 'password recovery persisted "%s", expected the new password\n' "$row" >&2
    return 1
  fi
}

register_flow_cleanup cleanup_project_fixture
seed_project_fixture

psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
  -v fixture_id="$FLOW_FIXTURE_ID" \
  -v initial_password="$FLOW_INITIAL_PASSWORD" >/dev/null <<'SQL'
UPDATE user_auths SET password = md5(:'initial_password') WHERE id = :'fixture_id';
SQL

run_flow_process timeout 30s node "$script_directory/forgot-password.js"

password_token=$(psql -v ON_ERROR_STOP=1 -At -h "${FLOW_POSTGRES_HOST:-postgres}" \
  -U rapida_user -d web_db \
  -v fixture_id="$FLOW_FIXTURE_ID" <<'SQL'
SELECT token
FROM user_auth_tokens
WHERE user_auth_id = :'fixture_id'
  AND token_type = 'password-token'
  AND status = 'ACTIVE'
ORDER BY id DESC
LIMIT 1;
SQL
)
if [ -z "$password_token" ]; then
  printf 'password recovery did not create a password token\n' >&2
  exit 1
fi
export FLOW_PASSWORD_TOKEN="$password_token"

run_flow_process timeout 30s node "$script_directory/create-password.js"
verify_password_recovery_fixture
