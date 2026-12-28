BEGIN;

SET LOCAL lock_timeout = '5s';

LOCK TABLE public.billing_plans, public.billing_plan_quotas, public.billing_subscriptions,
    public.billing_accounts, public.billing_plan_prices, public.billing_invoices,
    public.billing_operations, public.billing_operation_effects, public.billing_webhook_events,
    public.billing_provider_bindings
    IN ACCESS EXCLUSIVE MODE;

ALTER TABLE public.billing_operations DROP CONSTRAINT billing_operations_failed_effect_fk;
DROP TABLE public.billing_webhook_events;
DROP TABLE public.billing_operation_effects;
DROP TABLE public.billing_operations;
DROP TABLE public.billing_invoices;
DROP TABLE public.billing_plan_prices;
DROP TABLE public.billing_accounts;

DROP INDEX public.billing_subscriptions_provider_sync_idx;
DROP INDEX public.billing_subscriptions_pending_plan_idx;
ALTER TABLE public.billing_subscriptions
    DROP CONSTRAINT billing_subscriptions_cancellation_check,
    DROP CONSTRAINT billing_subscriptions_pending_change_check,
    DROP CONSTRAINT billing_subscriptions_pending_plan_fk,
    DROP CONSTRAINT billing_subscriptions_subscription_state_check,
    DROP CONSTRAINT billing_subscriptions_provider_price_check,
    DROP CONSTRAINT billing_subscriptions_provider_subscription_check,
    DROP CONSTRAINT billing_subscriptions_provider_subscription_unique,
    DROP CONSTRAINT billing_subscriptions_provider_binding_check,
    DROP CONSTRAINT billing_subscriptions_provider_binding_fk,
    DROP COLUMN provider_synced_at,
    DROP COLUMN pending_change_effective_at,
    DROP COLUMN pending_billing_plan_id,
    DROP COLUMN pending_change_kind,
    DROP COLUMN cancel_at_period_end,
    DROP COLUMN subscription_state,
    DROP COLUMN provider_price_id,
    DROP COLUMN provider_subscription_id,
    DROP COLUMN provider_binding_id;

ALTER TABLE public.billing_plan_quotas
    DROP CONSTRAINT billing_plan_quotas_allowance_check,
    DROP CONSTRAINT billing_plan_quotas_created_actor_check,
    DROP CONSTRAINT billing_plan_quotas_updated_actor_check,
    DROP COLUMN allowance_kind,
    DROP COLUMN created_actor_type,
    DROP COLUMN created_actor_id,
    DROP COLUMN updated_actor_type,
    DROP COLUMN updated_actor_id;

ALTER TABLE public.billing_plans
    DROP CONSTRAINT billing_plans_provider_product_unique,
    DROP CONSTRAINT billing_plans_provider_product_check,
    DROP CONSTRAINT billing_plans_provider_binding_check,
    DROP CONSTRAINT billing_plans_provider_binding_fk,
    DROP CONSTRAINT billing_plans_purchase_mode_check,
    DROP CONSTRAINT billing_plans_created_actor_check,
    DROP CONSTRAINT billing_plans_updated_actor_check,
    DROP COLUMN provider_product_id,
    DROP COLUMN provider_binding_id,
    DROP COLUMN purchase_mode,
    DROP COLUMN created_actor_type,
    DROP COLUMN created_actor_id,
    DROP COLUMN updated_actor_type,
    DROP COLUMN updated_actor_id;

DROP TABLE public.billing_provider_bindings;

COMMIT;
