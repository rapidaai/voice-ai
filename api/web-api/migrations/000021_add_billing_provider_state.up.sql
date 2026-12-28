BEGIN;

SET LOCAL lock_timeout = '5s';

CREATE TABLE public.billing_provider_bindings (
    id bigint DEFAULT 1 PRIMARY KEY CHECK (id = 1),
    provider character varying(20) NOT NULL,
    provider_account_id character varying(255) NOT NULL,
    environment character varying(255) NOT NULL,
    livemode boolean NOT NULL,
    created_date timestamp without time zone DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') NOT NULL,
    created_actor_type character varying(32) NOT NULL,
    created_actor_id bigint,
    updated_actor_type character varying(32),
    updated_actor_id bigint,
    CONSTRAINT billing_provider_bindings_provider_check CHECK (provider IN ('stripe', 'razorpay')),
    CONSTRAINT billing_provider_bindings_account_check CHECK (
        provider_account_id = btrim(provider_account_id) AND provider_account_id <> ''
    ),
    CONSTRAINT billing_provider_bindings_environment_check CHECK (environment = btrim(environment) AND environment <> ''),
    CONSTRAINT billing_provider_bindings_created_actor_check CHECK (
        (created_actor_type = 'unknown' AND created_actor_id IS NULL) OR
        (created_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND created_actor_id IS NOT NULL AND created_actor_id > 0)
    ),
    CONSTRAINT billing_provider_bindings_updated_actor_check CHECK (
        updated_actor_type IS NULL AND updated_actor_id IS NULL
    )
);

ALTER TABLE public.billing_plans
    ADD COLUMN purchase_mode character varying(20) DEFAULT 'NONE' NOT NULL,
    ADD COLUMN provider_binding_id bigint,
    ADD COLUMN provider_product_id character varying(255),
    ADD COLUMN created_actor_type character varying(32),
    ADD COLUMN created_actor_id bigint,
    ADD COLUMN updated_actor_type character varying(32),
    ADD COLUMN updated_actor_id bigint,
    ADD CONSTRAINT billing_plans_provider_binding_fk FOREIGN KEY (provider_binding_id)
        REFERENCES public.billing_provider_bindings (id) ON DELETE RESTRICT,
    ADD CONSTRAINT billing_plans_provider_binding_check CHECK (
        (provider_product_id IS NULL) = (provider_binding_id IS NULL)
    ),
    ADD CONSTRAINT billing_plans_purchase_mode_check CHECK (purchase_mode IN ('NONE', 'SELF_SERVE', 'SALES')),
    ADD CONSTRAINT billing_plans_provider_product_check CHECK (
        provider_product_id IS NULL OR (provider_product_id = btrim(provider_product_id) AND provider_product_id <> '')
    ),
    ADD CONSTRAINT billing_plans_provider_product_unique UNIQUE (provider_product_id);

UPDATE public.billing_plans SET created_actor_type = 'unknown', created_actor_id = NULL;

ALTER TABLE public.billing_plans
    ALTER COLUMN created_actor_type SET NOT NULL,
    ADD CONSTRAINT billing_plans_created_actor_check CHECK (
        (created_actor_type = 'unknown' AND created_actor_id IS NULL) OR
        (created_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND created_actor_id IS NOT NULL AND created_actor_id > 0)
    ),
    ADD CONSTRAINT billing_plans_updated_actor_check CHECK (
        (updated_actor_type IS NULL AND updated_actor_id IS NULL) OR
        (updated_actor_type IS NOT NULL AND updated_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND updated_actor_id IS NOT NULL AND updated_actor_id > 0)
    );

ALTER TABLE public.billing_plan_quotas
    ADD COLUMN allowance_kind character varying(20),
    ADD COLUMN created_actor_type character varying(32),
    ADD COLUMN created_actor_id bigint,
    ADD COLUMN updated_actor_type character varying(32),
    ADD COLUMN updated_actor_id bigint;

UPDATE public.billing_plan_quotas
SET allowance_kind = CASE WHEN quota_limit = -1 THEN 'UNLIMITED' ELSE 'LIMITED' END,
    created_actor_type = 'unknown', created_actor_id = NULL;

ALTER TABLE public.billing_plan_quotas
    ALTER COLUMN allowance_kind SET NOT NULL,
    ALTER COLUMN created_actor_type SET NOT NULL,
    ADD CONSTRAINT billing_plan_quotas_created_actor_check CHECK (
        (created_actor_type = 'unknown' AND created_actor_id IS NULL) OR
        (created_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND created_actor_id IS NOT NULL AND created_actor_id > 0)
    ),
    ADD CONSTRAINT billing_plan_quotas_updated_actor_check CHECK (
        (updated_actor_type IS NULL AND updated_actor_id IS NULL) OR
        (updated_actor_type IS NOT NULL AND updated_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND updated_actor_id IS NOT NULL AND updated_actor_id > 0)
    ),
    ADD CONSTRAINT billing_plan_quotas_allowance_check CHECK (
        (allowance_kind = 'LIMITED' AND quota_limit >= 0) OR
        (allowance_kind = 'UNLIMITED' AND quota_limit = -1) OR
        (allowance_kind IN ('STARTER', 'CUSTOM') AND quota_limit = 0)
    );

ALTER TABLE public.billing_subscriptions
    ADD COLUMN provider_binding_id bigint,
    ADD COLUMN provider_subscription_id character varying(255),
    ADD COLUMN provider_price_id character varying(255),
    ADD COLUMN subscription_state character varying(32) DEFAULT 'UNLINKED' NOT NULL,
    ADD COLUMN cancel_at_period_end boolean DEFAULT false NOT NULL,
    ADD COLUMN pending_change_kind character varying(32),
    ADD COLUMN pending_billing_plan_id bigint,
    ADD COLUMN pending_change_effective_at timestamp without time zone,
    ADD COLUMN provider_synced_at timestamp without time zone,
    ADD CONSTRAINT billing_subscriptions_provider_binding_fk FOREIGN KEY (provider_binding_id)
        REFERENCES public.billing_provider_bindings (id) ON DELETE RESTRICT,
    ADD CONSTRAINT billing_subscriptions_provider_binding_check CHECK (
        provider_binding_id IS NOT NULL OR (
            subscription_state = 'UNLINKED' AND provider_subscription_id IS NULL AND provider_price_id IS NULL
            AND NOT cancel_at_period_end AND pending_change_kind IS NULL AND pending_billing_plan_id IS NULL
            AND pending_change_effective_at IS NULL AND provider_synced_at IS NULL
        )
    ),
    ADD CONSTRAINT billing_subscriptions_provider_subscription_unique UNIQUE (provider_subscription_id),
    ADD CONSTRAINT billing_subscriptions_provider_subscription_check CHECK (
        provider_subscription_id IS NULL OR
        (provider_subscription_id = btrim(provider_subscription_id) AND provider_subscription_id <> '')
    ),
    ADD CONSTRAINT billing_subscriptions_provider_price_check CHECK (
        provider_price_id IS NULL OR
        (provider_price_id = btrim(provider_price_id) AND provider_price_id <> '' AND provider_subscription_id IS NOT NULL)
    ),
    ADD CONSTRAINT billing_subscriptions_subscription_state_check CHECK (
        (provider_subscription_id IS NULL AND subscription_state IN ('UNLINKED', 'CANCELED', 'EXPIRED', 'COMPLETED')) OR
        (provider_subscription_id IS NOT NULL AND subscription_state IN (
            'PENDING', 'ACTIVE', 'TRIALING', 'PAST_DUE', 'SUSPENDED', 'PAUSED', 'UNKNOWN'
        ))
    ),
    ADD CONSTRAINT billing_subscriptions_pending_plan_fk FOREIGN KEY (pending_billing_plan_id)
        REFERENCES public.billing_plans (id) ON DELETE RESTRICT,
    ADD CONSTRAINT billing_subscriptions_pending_change_check CHECK (
        (pending_change_kind IS NULL AND pending_billing_plan_id IS NULL AND pending_change_effective_at IS NULL) OR
        (pending_change_kind IS NOT NULL AND provider_subscription_id IS NOT NULL AND (
            (pending_change_kind = 'CANCEL' AND pending_billing_plan_id IS NULL) OR
            (pending_change_kind = 'SCHEDULED_CHANGE' AND pending_billing_plan_id IS NOT NULL
                AND pending_change_effective_at IS NOT NULL) OR
            pending_change_kind = 'PAYMENT_PENDING'
        ))
    ),
    ADD CONSTRAINT billing_subscriptions_cancellation_check CHECK (
        cancel_at_period_end = (pending_change_kind IS NOT DISTINCT FROM 'CANCEL')
    );

CREATE INDEX billing_subscriptions_pending_plan_idx
    ON public.billing_subscriptions (pending_billing_plan_id) WHERE pending_billing_plan_id IS NOT NULL;
CREATE INDEX billing_subscriptions_provider_sync_idx
    ON public.billing_subscriptions (provider_synced_at, organization_id) WHERE provider_subscription_id IS NOT NULL;

CREATE TABLE public.billing_accounts (
    id bigint PRIMARY KEY CHECK (id > 0),
    organization_id bigint NOT NULL UNIQUE CHECK (organization_id > 0),
    provider_binding_id bigint DEFAULT 1 NOT NULL,
    provider_customer_id character varying(255) UNIQUE,
    customer_snapshot jsonb DEFAULT '{}'::jsonb NOT NULL,
    payment_method_snapshot jsonb DEFAULT '{}'::jsonb NOT NULL,
    tax_id_snapshot jsonb DEFAULT '[]'::jsonb NOT NULL,
    synced_at timestamp without time zone,
    created_date timestamp without time zone DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') NOT NULL,
    updated_date timestamp without time zone,
    created_actor_type character varying(32) NOT NULL,
    created_actor_id bigint,
    updated_actor_type character varying(32),
    updated_actor_id bigint,
    CONSTRAINT billing_accounts_organization_fk FOREIGN KEY (organization_id)
        REFERENCES public.organizations (id) ON DELETE RESTRICT,
    CONSTRAINT billing_accounts_provider_binding_fk FOREIGN KEY (provider_binding_id)
        REFERENCES public.billing_provider_bindings (id) ON DELETE RESTRICT,
    CONSTRAINT billing_accounts_customer_check CHECK (
        provider_customer_id IS NULL OR (provider_customer_id = btrim(provider_customer_id) AND provider_customer_id <> '')
    ),
    CONSTRAINT billing_accounts_customer_snapshot_check CHECK (jsonb_typeof(customer_snapshot) = 'object'),
    CONSTRAINT billing_accounts_payment_method_snapshot_check CHECK (jsonb_typeof(payment_method_snapshot) = 'object'),
    CONSTRAINT billing_accounts_tax_id_snapshot_check CHECK (jsonb_typeof(tax_id_snapshot) = 'array'),
    CONSTRAINT billing_accounts_unlinked_snapshot_check CHECK (
        provider_customer_id IS NOT NULL OR (
            customer_snapshot = '{}'::jsonb AND payment_method_snapshot = '{}'::jsonb
            AND tax_id_snapshot = '[]'::jsonb AND synced_at IS NULL
        )
    ),
    CONSTRAINT billing_accounts_created_actor_check CHECK (
        (created_actor_type = 'unknown' AND created_actor_id IS NULL) OR
        (created_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND created_actor_id IS NOT NULL AND created_actor_id > 0)
    ),
    CONSTRAINT billing_accounts_updated_actor_check CHECK (
        (updated_actor_type IS NULL AND updated_actor_id IS NULL) OR
        (updated_actor_type IS NOT NULL AND updated_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND updated_actor_id IS NOT NULL AND updated_actor_id > 0)
    )
);

CREATE INDEX billing_accounts_sync_idx
    ON public.billing_accounts (synced_at, organization_id) WHERE provider_customer_id IS NOT NULL;

CREATE TABLE public.billing_plan_prices (
    id bigint PRIMARY KEY CHECK (id > 0),
    billing_plan_id bigint NOT NULL CHECK (billing_plan_id > 0),
    billing_interval character varying(20) NOT NULL,
    currency character varying(10) NOT NULL,
    unit_amount bigint NOT NULL CHECK (unit_amount >= 0),
    provider_binding_id bigint,
    provider_price_id character varying(255) UNIQUE,
    active boolean DEFAULT true NOT NULL,
    created_date timestamp without time zone DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') NOT NULL,
    updated_date timestamp without time zone,
    created_actor_type character varying(32) NOT NULL,
    created_actor_id bigint,
    updated_actor_type character varying(32),
    updated_actor_id bigint,
    CONSTRAINT billing_plan_prices_plan_fk FOREIGN KEY (billing_plan_id)
        REFERENCES public.billing_plans (id) ON DELETE RESTRICT,
    CONSTRAINT billing_plan_prices_provider_binding_fk FOREIGN KEY (provider_binding_id)
        REFERENCES public.billing_provider_bindings (id) ON DELETE RESTRICT,
    CONSTRAINT billing_plan_prices_plan_interval_unique UNIQUE (billing_plan_id, billing_interval),
    CONSTRAINT billing_plan_prices_interval_check CHECK (billing_interval IN ('monthly', 'yearly')),
    CONSTRAINT billing_plan_prices_currency_check CHECK (currency ~ '^[a-z]{3}$'),
    CONSTRAINT billing_plan_prices_provider_price_check CHECK (
        provider_price_id IS NULL OR (provider_price_id = btrim(provider_price_id) AND provider_price_id <> '')
    ),
    CONSTRAINT billing_plan_prices_provider_binding_check CHECK (
        (provider_price_id IS NULL) = (provider_binding_id IS NULL)
    ),
    CONSTRAINT billing_plan_prices_created_actor_check CHECK (
        (created_actor_type = 'unknown' AND created_actor_id IS NULL) OR
        (created_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND created_actor_id IS NOT NULL AND created_actor_id > 0)
    ),
    CONSTRAINT billing_plan_prices_updated_actor_check CHECK (
        (updated_actor_type IS NULL AND updated_actor_id IS NULL) OR
        (updated_actor_type IS NOT NULL AND updated_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND updated_actor_id IS NOT NULL AND updated_actor_id > 0)
    )
);

CREATE TABLE public.billing_invoices (
    id bigint PRIMARY KEY CHECK (id > 0),
    organization_id bigint NOT NULL CHECK (organization_id > 0),
    provider_invoice_id character varying(255) NOT NULL UNIQUE,
    provider_subscription_id character varying(255),
    number character varying(255),
    status character varying(32) NOT NULL,
    plan_name character varying(100) DEFAULT '' NOT NULL,
    currency character varying(10) NOT NULL,
    subtotal bigint NOT NULL,
    tax bigint,
    tax_status character varying(32) NOT NULL,
    total bigint NOT NULL,
    amount_due bigint NOT NULL CHECK (amount_due >= 0),
    amount_paid bigint NOT NULL CHECK (amount_paid >= 0),
    amount_remaining bigint NOT NULL CHECK (amount_remaining >= 0),
    last_payment_attempt_failed boolean DEFAULT false NOT NULL,
    payment_action_required boolean DEFAULT false NOT NULL,
    period_start timestamp without time zone,
    period_end timestamp without time zone,
    issued_at timestamp without time zone NOT NULL,
    due_at timestamp without time zone,
    paid_at timestamp without time zone,
    hosted_invoice_url text,
    invoice_pdf_url text,
    synced_at timestamp without time zone NOT NULL,
    created_date timestamp without time zone DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') NOT NULL,
    updated_date timestamp without time zone,
    created_actor_type character varying(32) NOT NULL,
    created_actor_id bigint,
    updated_actor_type character varying(32),
    updated_actor_id bigint,
    CONSTRAINT billing_invoices_account_fk FOREIGN KEY (organization_id)
        REFERENCES public.billing_accounts (organization_id) ON DELETE RESTRICT,
    CONSTRAINT billing_invoices_provider_invoice_check CHECK (
        provider_invoice_id = btrim(provider_invoice_id) AND provider_invoice_id <> ''
    ),
    CONSTRAINT billing_invoices_provider_subscription_check CHECK (
        provider_subscription_id IS NULL OR
        (provider_subscription_id = btrim(provider_subscription_id) AND provider_subscription_id <> '')
    ),
    CONSTRAINT billing_invoices_number_check CHECK (number IS NULL OR (number = btrim(number) AND number <> '')),
    CONSTRAINT billing_invoices_status_check CHECK (status IN ('OPEN', 'PAID', 'VOID', 'UNCOLLECTIBLE', 'EXPIRED')),
    CONSTRAINT billing_invoices_currency_check CHECK (currency ~ '^[a-z]{3}$'),
    CONSTRAINT billing_invoices_tax_status_check CHECK (
        tax_status IN ('CALCULATED', 'REQUIRES_LOCATION', 'FAILED', 'NOT_ENABLED', 'UNAVAILABLE')
    ),
    CONSTRAINT billing_invoices_calculated_tax_check CHECK (tax_status <> 'CALCULATED' OR tax IS NOT NULL),
    CONSTRAINT billing_invoices_unavailable_tax_check CHECK (tax_status <> 'UNAVAILABLE' OR tax IS NULL),
    CONSTRAINT billing_invoices_period_check CHECK (
        (period_start IS NULL AND period_end IS NULL) OR
        (period_start IS NOT NULL AND period_end IS NOT NULL AND period_end >= period_start)
    ),
    CONSTRAINT billing_invoices_paid_check CHECK ((status = 'PAID') = (paid_at IS NOT NULL)),
    CONSTRAINT billing_invoices_hosted_url_check CHECK (
        hosted_invoice_url IS NULL OR (hosted_invoice_url = btrim(hosted_invoice_url) AND hosted_invoice_url <> '')
    ),
    CONSTRAINT billing_invoices_pdf_url_check CHECK (
        invoice_pdf_url IS NULL OR (invoice_pdf_url = btrim(invoice_pdf_url) AND invoice_pdf_url <> '')
    ),
    CONSTRAINT billing_invoices_created_actor_check CHECK (
        (created_actor_type = 'unknown' AND created_actor_id IS NULL) OR
        (created_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND created_actor_id IS NOT NULL AND created_actor_id > 0)
    ),
    CONSTRAINT billing_invoices_updated_actor_check CHECK (
        (updated_actor_type IS NULL AND updated_actor_id IS NULL) OR
        (updated_actor_type IS NOT NULL AND updated_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND updated_actor_id IS NOT NULL AND updated_actor_id > 0)
    )
);

CREATE INDEX billing_invoices_organization_issued_idx
    ON public.billing_invoices (organization_id, issued_at DESC, id DESC);
CREATE INDEX billing_invoices_outstanding_idx
    ON public.billing_invoices (organization_id, currency) WHERE status = 'OPEN';
CREATE INDEX billing_invoices_paid_idx
    ON public.billing_invoices (organization_id, paid_at, currency) WHERE status = 'PAID';

CREATE TABLE public.billing_operations (
    id bigint PRIMARY KEY CHECK (id > 0),
    organization_id bigint NOT NULL CHECK (organization_id > 0),
    provider_binding_id bigint DEFAULT 1 NOT NULL,
    kind character varying(20) NOT NULL,
    idempotency_key uuid NOT NULL,
    request_hash character varying(64) NOT NULL,
    request jsonb NOT NULL,
    state character varying(32) DEFAULT 'OPEN' NOT NULL,
    reserves boolean NOT NULL,
    failed_effect character varying(32),
    result jsonb,
    result_expires_at timestamp without time zone,
    error jsonb,
    created_actor_type character varying(32) NOT NULL,
    created_actor_id bigint NOT NULL,
    created_date timestamp without time zone DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') NOT NULL,
    updated_date timestamp without time zone DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') NOT NULL,
    updated_actor_type character varying(32),
    updated_actor_id bigint,
    CONSTRAINT billing_operations_organization_fk FOREIGN KEY (organization_id)
        REFERENCES public.organizations (id) ON DELETE RESTRICT,
    CONSTRAINT billing_operations_provider_binding_fk FOREIGN KEY (provider_binding_id)
        REFERENCES public.billing_provider_bindings (id) ON DELETE RESTRICT,
    CONSTRAINT billing_operations_idempotency_unique UNIQUE (organization_id, kind, idempotency_key),
    CONSTRAINT billing_operations_kind_check CHECK (kind IN ('checkout', 'management')),
    CONSTRAINT billing_operations_request_hash_check CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    CONSTRAINT billing_operations_request_check CHECK (jsonb_typeof(request) = 'object'),
    CONSTRAINT billing_operations_state_check CHECK (state IN ('OPEN', 'COMPLETED', 'FAILED', 'NEEDS_OPERATOR')),
    CONSTRAINT billing_operations_reservation_check CHECK (kind <> 'checkout' OR reserves),
    CONSTRAINT billing_operations_created_actor_check CHECK (
        created_actor_type = 'user' AND created_actor_id IS NOT NULL AND created_actor_id > 0
    ),
    CONSTRAINT billing_operations_result_check CHECK (
        (state = 'COMPLETED' AND result IS NOT NULL AND jsonb_typeof(result) = 'object' AND result_expires_at IS NOT NULL) OR
        (state <> 'COMPLETED' AND result IS NULL AND result_expires_at IS NULL)
    ),
    CONSTRAINT billing_operations_error_check CHECK (error IS NULL OR jsonb_typeof(error) = 'object'),
    CONSTRAINT billing_operations_failure_check CHECK (
        (state <> 'FAILED' OR error IS NOT NULL) AND (failed_effect IS NULL OR state = 'FAILED')
    ),
    CONSTRAINT billing_operations_updated_actor_check CHECK (
        (updated_actor_type IS NULL AND updated_actor_id IS NULL) OR
        (updated_actor_type IS NOT NULL AND updated_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND updated_actor_id IS NOT NULL AND updated_actor_id > 0)
    )
);

CREATE UNIQUE INDEX billing_operations_reservation_idx
    ON public.billing_operations (organization_id) WHERE reserves AND state IN ('OPEN', 'NEEDS_OPERATOR');
CREATE INDEX billing_operations_recovery_idx
    ON public.billing_operations (updated_date, id) WHERE state = 'OPEN';
CREATE INDEX billing_operations_organization_created_idx
    ON public.billing_operations (organization_id, created_date DESC, id DESC);

CREATE TABLE public.billing_operation_effects (
    operation_id bigint NOT NULL CHECK (operation_id > 0),
    effect character varying(32) NOT NULL,
    idempotency_key character varying(255) NOT NULL UNIQUE,
    request jsonb NOT NULL,
    first_attempted_at timestamp without time zone DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') NOT NULL,
    attempts integer DEFAULT 1 NOT NULL CHECK (attempts > 0),
    outcome character varying(20) DEFAULT 'ATTEMPTED' NOT NULL,
    provider_object_id character varying(255),
    last_error text,
    created_actor_type character varying(32) NOT NULL,
    created_actor_id bigint,
    updated_actor_type character varying(32),
    updated_actor_id bigint,
    CONSTRAINT billing_operation_effects_pkey PRIMARY KEY (operation_id, effect),
    CONSTRAINT billing_operation_effects_operation_fk FOREIGN KEY (operation_id)
        REFERENCES public.billing_operations (id) ON DELETE RESTRICT,
    CONSTRAINT billing_operation_effects_effect_check CHECK (
        effect IN ('customer', 'checkout_expire', 'checkout_session', 'management_session')
    ),
    CONSTRAINT billing_operation_effects_key_check CHECK (
        idempotency_key = btrim(idempotency_key) AND idempotency_key <> ''
    ),
    CONSTRAINT billing_operation_effects_request_check CHECK (jsonb_typeof(request) = 'object'),
    CONSTRAINT billing_operation_effects_outcome_check CHECK (outcome IN ('ATTEMPTED', 'CONFIRMED', 'REJECTED')),
    CONSTRAINT billing_operation_effects_object_check CHECK (
        provider_object_id IS NULL OR (provider_object_id = btrim(provider_object_id) AND provider_object_id <> '')
    ),
    CONSTRAINT billing_operation_effects_confirmation_check CHECK (outcome <> 'CONFIRMED' OR provider_object_id IS NOT NULL),
    CONSTRAINT billing_operation_effects_created_actor_check CHECK (
        (created_actor_type = 'unknown' AND created_actor_id IS NULL) OR
        (created_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND created_actor_id IS NOT NULL AND created_actor_id > 0)
    ),
    CONSTRAINT billing_operation_effects_updated_actor_check CHECK (
        (updated_actor_type IS NULL AND updated_actor_id IS NULL) OR
        (updated_actor_type IS NOT NULL AND updated_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND updated_actor_id IS NOT NULL AND updated_actor_id > 0)
    )
);

ALTER TABLE public.billing_operations
    ADD CONSTRAINT billing_operations_failed_effect_fk FOREIGN KEY (id, failed_effect)
        REFERENCES public.billing_operation_effects (operation_id, effect) ON DELETE RESTRICT;

CREATE TABLE public.billing_webhook_events (
    id bigint PRIMARY KEY CHECK (id > 0),
    provider_binding_id bigint DEFAULT 1 NOT NULL,
    provider_event_id character varying(255) NOT NULL UNIQUE,
    type character varying(255) NOT NULL,
    provider_object_id character varying(255) NOT NULL,
    created timestamp without time zone NOT NULL,
    received_at timestamp without time zone DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') NOT NULL,
    processed_at timestamp without time zone,
    attempts integer DEFAULT 0 NOT NULL CHECK (attempts >= 0),
    outcome character varying(20) DEFAULT 'PENDING' NOT NULL,
    next_attempt_at timestamp without time zone DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC'),
    last_error text,
    created_actor_type character varying(32) NOT NULL,
    created_actor_id bigint,
    updated_actor_type character varying(32),
    updated_actor_id bigint,
    CONSTRAINT billing_webhook_events_provider_binding_fk FOREIGN KEY (provider_binding_id)
        REFERENCES public.billing_provider_bindings (id) ON DELETE RESTRICT,
    CONSTRAINT billing_webhook_events_provider_event_check CHECK (
        provider_event_id = btrim(provider_event_id) AND provider_event_id <> ''
    ),
    CONSTRAINT billing_webhook_events_type_check CHECK (type = btrim(type) AND type <> ''),
    CONSTRAINT billing_webhook_events_object_check CHECK (
        provider_object_id = btrim(provider_object_id) AND provider_object_id <> ''
    ),
    CONSTRAINT billing_webhook_events_outcome_check CHECK (
        outcome IN ('PENDING', 'RETRYING', 'PROCESSED', 'FAILED', 'QUARANTINED')
    ),
    CONSTRAINT billing_webhook_events_processing_check CHECK (
        (outcome IN ('PENDING', 'RETRYING') AND processed_at IS NULL AND next_attempt_at IS NOT NULL) OR
        (outcome IN ('PROCESSED', 'FAILED', 'QUARANTINED') AND processed_at IS NOT NULL
            AND next_attempt_at IS NULL AND attempts > 0)
    ),
    CONSTRAINT billing_webhook_events_created_actor_check CHECK (
        (created_actor_type = 'unknown' AND created_actor_id IS NULL) OR
        (created_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND created_actor_id IS NOT NULL AND created_actor_id > 0)
    ),
    CONSTRAINT billing_webhook_events_updated_actor_check CHECK (
        (updated_actor_type IS NULL AND updated_actor_id IS NULL) OR
        (updated_actor_type IS NOT NULL AND updated_actor_type IN ('user', 'project', 'organization', 'service', 'system')
            AND updated_actor_id IS NOT NULL AND updated_actor_id > 0)
    )
);

CREATE INDEX billing_webhook_events_pending_idx
    ON public.billing_webhook_events (next_attempt_at, id) WHERE outcome IN ('PENDING', 'RETRYING');
CREATE INDEX billing_webhook_events_object_idx
    ON public.billing_webhook_events (provider_object_id, created DESC, id DESC);

COMMIT;
