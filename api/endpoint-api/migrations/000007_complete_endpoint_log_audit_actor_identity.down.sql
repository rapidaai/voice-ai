BEGIN;

SET LOCAL lock_timeout = '5s';

LOCK TABLE public.endpoint_logs IN ACCESS EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.endpoint_logs) THEN
        RAISE EXCEPTION 'endpoint log audit actor rollback requires an empty endpoint_logs table';
    END IF;
END
$$;

ALTER TABLE public.endpoint_logs
    DROP CONSTRAINT audit_created_actor_pair,
    DROP CONSTRAINT audit_updated_actor_pair,
    DROP COLUMN created_actor_type,
    DROP COLUMN created_actor_id,
    DROP COLUMN updated_actor_type,
    DROP COLUMN updated_actor_id;

COMMIT;
