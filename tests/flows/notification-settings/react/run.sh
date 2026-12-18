#!/bin/sh
set -eu

readonly flow_channel='email'
readonly flow_event_type='call.completed'

export FLOW_FIXTURE_ID='8500201'
export FLOW_PROJECT_ID='8501201'
export FLOW_EMAIL='ci-flow-notification-settings-react@example.invalid'
export FLOW_TOKEN='ci-flow-notification-settings-react-token'
export FLOW_ORGANIZATION='CI Notification Settings React Organization'
export FLOW_PROJECT='CI Notification Settings React Project'
export FLOW_CHANNEL="$flow_channel"
export FLOW_EVENT_TYPE="$flow_event_type"

script_directory=$(cd "$(dirname "$0")" && pwd)
# shellcheck disable=SC1091
. "$script_directory/../../process-lifecycle.sh"
# shellcheck disable=SC1091
. "$script_directory/../../project-fixture.sh"

cleanup_notification_settings_fixture() {
  cleanup_status=0
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
    -v fixture_id="$FLOW_FIXTURE_ID" >/dev/null <<'SQL' || cleanup_status=$?
DELETE FROM notification_settings WHERE user_auth_id = :'fixture_id';
SQL
  cleanup_project_fixture || cleanup_status=$?
  return "$cleanup_status"
}

verify_notification_settings_fixture() {
  row=$(psql -v ON_ERROR_STOP=1 -At -F '|' -h "${FLOW_POSTGRES_HOST:-postgres}" \
    -U rapida_user -d web_db \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v channel="$FLOW_CHANNEL" \
    -v event_type="$FLOW_EVENT_TYPE" <<'SQL'
SELECT enabled, status
FROM notification_settings
WHERE user_auth_id = :'fixture_id'
  AND channel = :'channel'
  AND event_type = :'event_type';
SQL
)
  if [ "$row" != 't|ACTIVE' ]; then
    printf 'notification settings persisted "%s", expected an enabled active setting\n' "$row" >&2
    return 1
  fi
}

register_flow_cleanup cleanup_notification_settings_fixture
cleanup_notification_settings_fixture
seed_project_fixture

run_flow_process timeout 30s node "$script_directory/notification-settings.js"
verify_notification_settings_fixture
