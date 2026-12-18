BEGIN;

SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

-- Deployment orchestration must stop preceding writers. This lock protects only this transaction.
LOCK TABLE public.call_contexts IN ACCESS EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM public.call_contexts
        WHERE status NOT IN ('completed', 'failed', 'cancelled')
    ) THEN
        RAISE EXCEPTION 'call context auth principal migration requires zero nonterminal rows';
    END IF;
END
$$;

ALTER TABLE public.call_contexts
    ADD COLUMN auth_principal jsonb;

COMMIT;
