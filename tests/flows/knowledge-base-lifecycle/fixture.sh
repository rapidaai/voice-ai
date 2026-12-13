#!/bin/sh

cleanup_knowledge_rows() {
  assert_project_fixture_ownership || return
  psql -v ON_ERROR_STOP=1 -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d assistant_db \
    -v project_id="$FLOW_PROJECT_ID" \
    -v fixture_id="$FLOW_FIXTURE_ID" >/dev/null <<'SQL'
CREATE TEMP TABLE flow_knowledges AS
SELECT id FROM knowledges
WHERE project_id = :'project_id' AND organization_id = :'fixture_id';

CREATE TEMP TABLE flow_knowledge_assistants AS
SELECT id FROM assistants
WHERE project_id = :'project_id' AND organization_id = :'fixture_id';

CREATE TEMP TABLE flow_assistant_knowledges AS
SELECT id FROM assistant_knowledges
WHERE assistant_id IN (SELECT id FROM flow_knowledge_assistants)
   OR knowledge_id IN (SELECT id FROM flow_knowledges);

DELETE FROM assistant_knowledge_reranker_options
WHERE assistant_knowledge_id IN (SELECT id FROM flow_assistant_knowledges);
DELETE FROM assistant_knowledge_logs
WHERE project_id = :'project_id' AND organization_id = :'fixture_id';
DELETE FROM assistant_knowledges
WHERE id IN (SELECT id FROM flow_assistant_knowledges);
DELETE FROM knowledge_document_segments
WHERE knowledge_id IN (SELECT id FROM flow_knowledges);
DELETE FROM knowledge_document_process_rules
WHERE knowledge_document_id IN (
  SELECT id FROM knowledge_documents WHERE knowledge_id IN (SELECT id FROM flow_knowledges)
);
DELETE FROM knowledge_documents
WHERE knowledge_id IN (SELECT id FROM flow_knowledges);
DELETE FROM knowledge_logs
WHERE project_id = :'project_id' AND organization_id = :'fixture_id';
DELETE FROM knowledge_embedding_model_options
WHERE knowledge_id IN (SELECT id FROM flow_knowledges);
DELETE FROM knowledge_tags
WHERE knowledge_id IN (SELECT id FROM flow_knowledges);
DELETE FROM knowledges WHERE id IN (SELECT id FROM flow_knowledges);
SQL
}

cleanup_knowledge_base_fixture() {
  knowledge_cleanup_status=0
  cleanup_knowledge_rows || knowledge_cleanup_status=$?
  if [ "$knowledge_cleanup_status" -ne 0 ]; then
    return "$knowledge_cleanup_status"
  fi
  cleanup_project_fixture
}

verify_knowledge_base_fixture() {
  expected_knowledge=${FLOW_EXPECTED_KNOWLEDGE:-2}
  counts=$(psql -v ON_ERROR_STOP=1 -At -F '|' -h "${FLOW_POSTGRES_HOST:-postgres}" -U rapida_user -d assistant_db \
    -v project_id="$FLOW_PROJECT_ID" \
    -v fixture_id="$FLOW_FIXTURE_ID" <<'SQL'
WITH flow_knowledges AS (
  SELECT id, name, description, status FROM knowledges
  WHERE project_id = :'project_id' AND organization_id = :'fixture_id'
), flow_assistants AS (
  SELECT id FROM assistants
  WHERE project_id = :'project_id' AND organization_id = :'fixture_id'
)
SELECT
  (SELECT count(*) FROM flow_knowledges
   WHERE status = 'ACTIVE'
     AND name LIKE '% updated'
     AND description = 'Updated by the knowledge base lifecycle flow'),
  (SELECT count(*) FROM flow_knowledges),
  (SELECT count(*) FROM knowledge_tags
   WHERE knowledge_id IN (SELECT id FROM flow_knowledges)
     AND tag LIKE '%updated%'
     AND tag NOT LIKE '%initial%'),
  (SELECT count(*) FROM knowledge_embedding_model_options
   WHERE knowledge_id IN (SELECT id FROM flow_knowledges)
     AND key = 'model.name'
     AND value = 'text-embedding-3-small'),
  (SELECT count(*) FROM knowledge_documents
   WHERE knowledge_id IN (SELECT id FROM flow_knowledges)),
  (SELECT count(*) FROM assistant_knowledges
   WHERE assistant_id IN (SELECT id FROM flow_assistants)
     AND knowledge_id IN (SELECT id FROM flow_knowledges)
     AND status = 'ARCHIEVE'
     AND retrieval_method = 'hybrid-search'
     AND top_k = 8),
  (SELECT count(*) FROM assistant_knowledges
   WHERE assistant_id IN (SELECT id FROM flow_assistants)
     AND status = 'ACTIVE'),
  (SELECT count(*) FROM assistant_tags
   WHERE assistant_id IN (SELECT id FROM flow_assistants)
     AND tag LIKE '%knowledge%');
SQL
)
  expected="$expected_knowledge|$expected_knowledge|$expected_knowledge|$expected_knowledge|0|$expected_knowledge|0|$expected_knowledge"
  if [ "$counts" != "$expected" ]; then
    printf 'unexpected knowledge base counts: %s (expected %s)\n' "$counts" "$expected" >&2
    return 1
  fi
}
