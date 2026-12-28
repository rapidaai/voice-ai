BEGIN;

SET LOCAL lock_timeout = '5s';

LOCK TABLE public.organizations, public.organization_audit_events IN ACCESS EXCLUSIVE MODE;

DROP TABLE public.organization_audit_events;

ALTER TABLE public.organizations
    DROP COLUMN contact_phone,
    DROP COLUMN contact_name;

COMMIT;
