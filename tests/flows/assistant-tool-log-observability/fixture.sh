#!/bin/sh

cleanup_tool_log_fixture() {
  assert_project_fixture_ownership || return
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d assistant_db \
    -v project_id="$FLOW_PROJECT_ID" \
    -v fixture_id="$FLOW_FIXTURE_ID" >/dev/null <<'SQL'
DELETE FROM assistant_tool_logs
WHERE project_id = :'project_id' AND organization_id = :'fixture_id';
SQL
  cleanup_project_fixture
}

seed_tool_log_fixture() {
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d assistant_db \
    -v log_id="$FLOW_TOOL_LOG_ID" \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v project_id="$FLOW_PROJECT_ID" \
    -v assistant_id="$FLOW_ASSISTANT_ID" \
    -v conversation_id="$FLOW_CONVERSATION_ID" >/dev/null <<'SQL'
INSERT INTO assistant_tool_logs (
  id, project_id, organization_id, assistant_tool_name, assistant_id,
  assistant_conversation_id, assistant_conversation_message_id, asset_prefix,
  time_taken, tool_call_id, status, created_actor_type, created_actor_id
) VALUES (
  :'log_id', :'project_id', :'fixture_id', 'lookup_order', :'assistant_id',
  :'conversation_id', 'assistant-ci-tool-message', 'ci/tool/log',
  42, 'call_ci_tool', 'COMPLETE', 'user', :'fixture_id'
);
SQL
}

verify_tool_log_fixture() {
  count=$(psql -v ON_ERROR_STOP=1 -At -h "${FLOW_POSTGRES_HOST:-postgres}" \
    -U rapida_user -d assistant_db \
    -v log_id="$FLOW_TOOL_LOG_ID" \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v project_id="$FLOW_PROJECT_ID" <<'SQL'
SELECT count(*) FROM assistant_tool_logs
WHERE id = :'log_id'
  AND project_id = :'project_id'
  AND organization_id = :'fixture_id'
  AND status = 'COMPLETE'
  AND tool_call_id = 'call_ci_tool';
SQL
)
  if [ "$count" != '1' ]; then
    printf 'tool log fixture persisted %s matching rows, expected 1\n' "$count" >&2
    return 1
  fi
}
