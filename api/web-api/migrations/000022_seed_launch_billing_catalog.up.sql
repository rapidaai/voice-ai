BEGIN;

SET LOCAL lock_timeout = '5s';
SET LOCAL TIME ZONE 'UTC';

LOCK TABLE public.billing_plans, public.billing_plan_quotas, public.billing_plan_prices
    IN ACCESS EXCLUSIVE MODE;

UPDATE public.billing_plans SET is_default = false WHERE id = 1000000000000001;
UPDATE public.billing_plans SET purchase_mode = 'SALES', sort_order = 4 WHERE id = 1000000000000003;

INSERT INTO public.billing_plans (
    id, name, slug, description, is_default, is_active, sort_order,
    price_monthly, price_yearly, currency, stripe_url, purchase_mode, created_actor_type, created_actor_id
)
VALUES
    (1000000000000004, 'Launch', 'launch', 'For teams validating one production-ready voice AI assistant.',
     true, true, 1, 0, 0, 'usd', '', 'NONE', 'unknown', NULL),
    (1000000000000005, 'Scale', 'scale', 'For agencies, CPaaS, CCaaS, and product teams scaling live voice AI operations.',
     false, true, 2, 50000, 0, 'usd', '', 'SELF_SERVE', 'unknown', NULL),
    (1000000000000006, 'Grow', 'grow', 'For teams that need higher volume, more projects, and deeper operational support.',
     false, true, 3, 200000, 0, 'usd', '', 'SALES', 'unknown', NULL);

INSERT INTO public.billing_plan_quotas (
    id, billing_plan_id, resource_type, quota_limit, unit, allowance_kind, created_actor_type, created_actor_id
)
VALUES
    (2000000000000020, 1000000000000004, 'assistants', 1, 'count', 'LIMITED', 'unknown', NULL),
    (2000000000000021, 1000000000000004, 'endpoints', 3, 'count', 'LIMITED', 'unknown', NULL),
    (2000000000000022, 1000000000000004, 'projects', 1, 'count', 'LIMITED', 'unknown', NULL),
    (2000000000000023, 1000000000000004, 'log_retention_days', 10, 'day', 'LIMITED', 'unknown', NULL),
    (2000000000000024, 1000000000000004, 'connected_minutes', 0, 'minute', 'STARTER', 'unknown', NULL),
    (2000000000000025, 1000000000000004, 'concurrent_sessions', 0, 'count', 'STARTER', 'unknown', NULL),
    (2000000000000026, 1000000000000005, 'assistants', 4, 'count', 'LIMITED', 'unknown', NULL),
    (2000000000000027, 1000000000000005, 'endpoints', 20, 'count', 'LIMITED', 'unknown', NULL),
    (2000000000000028, 1000000000000005, 'projects', 3, 'count', 'LIMITED', 'unknown', NULL),
    (2000000000000029, 1000000000000005, 'log_retention_days', 30, 'day', 'LIMITED', 'unknown', NULL),
    (2000000000000030, 1000000000000005, 'connected_minutes', 100000, 'minute', 'LIMITED', 'unknown', NULL),
    (2000000000000031, 1000000000000005, 'concurrent_sessions', 200, 'count', 'LIMITED', 'unknown', NULL),
    (2000000000000032, 1000000000000006, 'assistants', -1, 'count', 'UNLIMITED', 'unknown', NULL),
    (2000000000000033, 1000000000000006, 'endpoints', -1, 'count', 'UNLIMITED', 'unknown', NULL),
    (2000000000000034, 1000000000000006, 'projects', 20, 'count', 'LIMITED', 'unknown', NULL),
    (2000000000000035, 1000000000000006, 'log_retention_days', 90, 'day', 'LIMITED', 'unknown', NULL),
    (2000000000000036, 1000000000000006, 'connected_minutes', 500000, 'minute', 'LIMITED', 'unknown', NULL),
    (2000000000000037, 1000000000000006, 'concurrent_sessions', 1000, 'count', 'LIMITED', 'unknown', NULL);

-- Grow gets a sales display price only.
-- Scale requires a verified provider price before its checkout mapping can be inserted.
INSERT INTO public.billing_plan_prices (
    id, billing_plan_id, billing_interval, currency, unit_amount, provider_price_id, provider_binding_id, active,
    created_actor_type, created_actor_id
)
VALUES (4000000000000001, 1000000000000006, 'monthly', 'usd', 200000, NULL, NULL, true, 'unknown', NULL);

COMMIT;
