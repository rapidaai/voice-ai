SET lock_timeout = '5s';

ALTER TABLE public.endpoint_logs
    ADD COLUMN created_actor_type varchar(32) NOT NULL DEFAULT 'unknown',
    ADD COLUMN created_actor_id bigint,
    ADD COLUMN updated_actor_type varchar(32),
    ADD COLUMN updated_actor_id bigint;

ALTER TABLE public.endpoint_logs
    ADD CONSTRAINT audit_created_actor_pair CHECK (
        (created_actor_type = 'unknown' AND created_actor_id IS NULL)
        OR (created_actor_type IN ('user', 'project', 'organization', 'service', 'system') AND created_actor_id IS NOT NULL AND created_actor_id > 0)
    ) NOT VALID,
    ADD CONSTRAINT audit_updated_actor_pair CHECK (
        (updated_actor_type IS NULL AND updated_actor_id IS NULL)
        OR (updated_actor_type IS NOT NULL AND updated_actor_type IN ('user', 'project', 'organization', 'service', 'system') AND updated_actor_id IS NOT NULL AND updated_actor_id > 0)
    ) NOT VALID;

ALTER TABLE public.endpoint_logs VALIDATE CONSTRAINT audit_created_actor_pair;
ALTER TABLE public.endpoint_logs VALIDATE CONSTRAINT audit_updated_actor_pair;

ALTER TABLE public.endpoint_logs
    ALTER COLUMN created_actor_type DROP DEFAULT;

RESET lock_timeout;
