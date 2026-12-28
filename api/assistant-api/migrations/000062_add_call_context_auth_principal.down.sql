BEGIN;

SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

LOCK TABLE public.call_contexts IN ACCESS EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM public.call_contexts
        WHERE auth_principal IS NOT NULL
    ) THEN
        RAISE EXCEPTION 'call context auth principal rollback requires every snapshot to be archived or purged';
    END IF;
END
$$;

ALTER TABLE public.call_contexts
    DROP COLUMN auth_principal;

COMMIT;
