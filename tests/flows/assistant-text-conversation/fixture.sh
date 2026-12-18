#!/bin/sh

text_conversation_vault_cache_key() {
  printf 'INTERNAL::GetCredential_%s__vlt__%s' "$FLOW_FIXTURE_ID" "$FLOW_VAULT_ID"
}

seed_text_conversation_vault() {
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v project_id="$FLOW_PROJECT_ID" \
    -v vault_id="$FLOW_VAULT_ID" \
    -v mock_url="$FLOW_MOCK_URL/v1" \
    -v mock_authorization="Bearer $FLOW_MOCK_TOKEN" >/dev/null <<'SQL'
INSERT INTO vaults (
  id, organization_id, project_id, provider, name, value, status,
  created_actor_type
) VALUES (
  :'vault_id', :'fixture_id', :'project_id', 'custom-llm:Custom LLM',
  'CI text conversation mock provider',
  json_build_object(
    'api_compatibility', 'openai_chat_completions',
    'base_url', :'mock_url',
    'headers', json_build_object('Authorization', :'mock_authorization')
  ),
  'ACTIVE', 'unknown'
);
SQL
  text_conversation_vault=$(psql -v ON_ERROR_STOP=1 -At -h "${FLOW_POSTGRES_HOST:-postgres}" \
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
    "$(text_conversation_vault_cache_key)" "$text_conversation_vault" >/dev/null
}

cleanup_text_conversation_logs() {
  assert_project_fixture_ownership || return
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d assistant_db \
    -v project_id="$FLOW_PROJECT_ID" \
    -v fixture_id="$FLOW_FIXTURE_ID" >/dev/null <<'SQL'
DELETE FROM assistant_http_logs
WHERE project_id = :'project_id' AND organization_id = :'fixture_id';
DELETE FROM assistant_tool_logs
WHERE project_id = :'project_id' AND organization_id = :'fixture_id';
SQL
}

cleanup_text_conversation_audits() {
  assert_project_fixture_ownership || return
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d integration_db \
    -v project_id="$FLOW_PROJECT_ID" \
    -v fixture_id="$FLOW_FIXTURE_ID" >/dev/null <<'SQL'
DELETE FROM external_audit_metadata
WHERE external_audit_id IN (
  SELECT id FROM external_audits
  WHERE project_id = :'project_id' AND organization_id = :'fixture_id'
);
DELETE FROM external_audits
WHERE project_id = :'project_id' AND organization_id = :'fixture_id';
SQL
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d web_db \
    -v project_id="$FLOW_PROJECT_ID" \
    -v fixture_id="$FLOW_FIXTURE_ID" >/dev/null <<'SQL'
DELETE FROM product_usages
WHERE project_id = :'project_id' AND organization_id = :'fixture_id';
SQL
}

cleanup_text_conversation_fixture() {
  text_cleanup_status=0
  redis-cli -h "${FLOW_REDIS_HOST:-redis}" DEL \
    "$(text_conversation_vault_cache_key)" >/dev/null || text_cleanup_status=$?
  cleanup_text_conversation_logs || text_cleanup_status=$?
  cleanup_text_conversation_audits || text_cleanup_status=$?
  if [ "$text_cleanup_status" -ne 0 ]; then
    return "$text_cleanup_status"
  fi
  cleanup_project_fixture
}

verify_text_conversation_fixture() {
  expected_conversations=${FLOW_EXPECTED_CONVERSATIONS:-2}
  counts=$(psql -v ON_ERROR_STOP=1 -At -F '|' -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d assistant_db \
    -v project_id="$FLOW_PROJECT_ID" \
    -v fixture_id="$FLOW_FIXTURE_ID" \
    -v user_text="$FLOW_USER_TEXT" \
    -v assistant_text="$FLOW_ASSISTANT_REPLY" <<'SQL'
WITH flow_conversations AS (
  SELECT id FROM assistant_conversations
  WHERE project_id = :'project_id' AND organization_id = :'fixture_id'
)
SELECT
  (SELECT count(*) FROM flow_conversations),
  (SELECT count(*) FROM assistant_conversation_messages
   WHERE assistant_conversation_id IN (SELECT id FROM flow_conversations)
     AND role = 'user' AND body = :'user_text' AND message_id LIKE 'user-%'),
  (SELECT count(*) FROM assistant_conversation_messages
   WHERE assistant_conversation_id IN (SELECT id FROM flow_conversations)
     AND role = 'assistant' AND body = :'assistant_text' AND message_id LIKE 'assistant-%'),
  (SELECT count(*) FROM assistant_conversation_message_metrics metric
   JOIN assistant_conversation_messages message
     ON message.message_id = metric.assistant_conversation_message_id
    AND message.assistant_conversation_id = metric.assistant_conversation_id
   WHERE metric.assistant_conversation_id IN (SELECT id FROM flow_conversations)
     AND message.role = 'user'
     AND metric.name = 'ci_feedback' AND metric.value = 'helpful'),
  (SELECT count(*) FROM assistant_http_logs
   WHERE project_id = :'project_id' AND organization_id = :'fixture_id'
     AND source_event IN ('retry.conversation.begin', 'retry.conversation.resume') AND retry_count = 1
     AND status = 'COMPLETE' AND response_status = 200);
SQL
)
  expected="$expected_conversations|$expected_conversations|$expected_conversations|$expected_conversations|$expected_conversations"
  if [ "$counts" != "$expected" ]; then
    printf 'unexpected text conversation counts: %s (expected %s)\n' "$counts" "$expected" >&2
    return 1
  fi
}
