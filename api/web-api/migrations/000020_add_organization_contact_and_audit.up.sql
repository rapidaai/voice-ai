BEGIN;

SET LOCAL lock_timeout = '5s';

ALTER TABLE public.organizations
    ADD COLUMN contact_name character varying(120) DEFAULT '' NOT NULL,
    ADD COLUMN contact_phone character varying(32) DEFAULT '' NOT NULL;

CREATE TABLE public.organization_audit_events (
    id bigint PRIMARY KEY CHECK (id > 0),
    organization_id bigint NOT NULL CHECK (organization_id > 0),
    created_date timestamp without time zone DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') NOT NULL,
    created_actor_type character varying(32) NOT NULL,
    created_actor_id bigint NOT NULL,
    updated_actor_type character varying(32),
    updated_actor_id bigint,
    action character varying(200) NOT NULL,
    category character varying(32) NOT NULL,
    outcome character varying(32) NOT NULL,
    summary text NOT NULL,
    CONSTRAINT organization_audit_events_organization_fk FOREIGN KEY (organization_id)
        REFERENCES public.organizations (id) ON DELETE RESTRICT,
    CONSTRAINT organization_audit_events_created_actor_check CHECK (
        created_actor_type IN ('user', 'service', 'system') AND created_actor_id > 0
    ),
    CONSTRAINT organization_audit_events_updated_actor_check CHECK (
        updated_actor_type IS NULL AND updated_actor_id IS NULL
    ),
    CONSTRAINT organization_audit_events_action_check CHECK (action = btrim(action) AND action <> ''),
    CONSTRAINT organization_audit_events_category_check CHECK (
        category IN ('ORGANIZATION', 'ACCESS', 'PROJECT', 'BILLING')
    ),
    CONSTRAINT organization_audit_events_outcome_check CHECK (outcome IN ('SUCCEEDED', 'FAILED')),
    CONSTRAINT organization_audit_events_summary_check CHECK (
        summary = btrim(summary) AND summary <> ''
    )
);

-- The application sanitizes summaries and resolves actor display details.
CREATE INDEX organization_audit_events_organization_created_idx
    ON public.organization_audit_events (organization_id, created_date DESC, id DESC);
CREATE INDEX organization_audit_events_organization_actor_idx
    ON public.organization_audit_events (organization_id, created_actor_id, created_date DESC, id DESC);
CREATE INDEX organization_audit_events_organization_category_idx
    ON public.organization_audit_events (organization_id, category, created_date DESC, id DESC);
CREATE INDEX organization_audit_events_organization_outcome_idx
    ON public.organization_audit_events (organization_id, outcome, created_date DESC, id DESC);

COMMIT;
