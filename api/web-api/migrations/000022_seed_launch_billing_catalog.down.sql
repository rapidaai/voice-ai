BEGIN;

SET LOCAL lock_timeout = '5s';
SET LOCAL TIME ZONE 'UTC';

LOCK TABLE public.billing_plans, public.billing_plan_quotas, public.billing_plan_prices
    IN ACCESS EXCLUSIVE MODE;

DELETE FROM public.billing_plan_prices WHERE id = 4000000000000001;
DELETE FROM public.billing_plan_quotas WHERE id BETWEEN 2000000000000020 AND 2000000000000037;
DELETE FROM public.billing_plans WHERE id IN (1000000000000004, 1000000000000005, 1000000000000006);

UPDATE public.billing_plans SET is_default = true WHERE id = 1000000000000001;
UPDATE public.billing_plans SET purchase_mode = 'NONE', sort_order = 3 WHERE id = 1000000000000003;

COMMIT;
