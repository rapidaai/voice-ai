import { useContext, useEffect, useRef, useState } from 'react';
import type { ServiceError } from '@rapidaai/react';
import { PageHeader } from '@/app/components/layout/page-header';
import { pageContentBoundaryClassName } from '@/app/components/layout/page-content';
import { Helmet } from '@/app/components/app-shell/helmet';
import { AuthContext } from '@/context/auth-context';
import { ConsoleAccess, useAccess } from '@/access';
import { Tab } from '@/app/components/ui/primitives';
import { EmptyState, PageLoading } from '@/app/components/ui/feedback';
import {
  billingHttpsUrl,
  createBillingCheckoutSession,
  createBillingManagementSession,
  getBillingOverview,
  listBillingPlans,
  type BillingAuth,
  type BillingManagementAction,
  type BillingOverview,
  type BillingPlan,
} from '@/clients/billing.client';
import { Utilization, type UtilizationProject } from './utilization';
import { Payments } from './payments';
import { Invoices } from './invoices';
import { Packages } from './packages';
import { PackageUsage } from './package-usage';
import { HostedBillingDialog } from './payment-dialogs';

type BillingDialog =
  | { action: 'CHECKOUT'; plan: BillingPlan }
  | { action: BillingManagementAction };

export function BillingPaymentsPage() {
  const { getCurrentOrganization, authentication, token } =
    useContext(AuthContext);
  const organization = getCurrentOrganization?.();
  const userId = authentication?.user?.id || '';
  const credential = token?.token || '';
  const session = useRef({ token: credential, version: 0 });
  if (session.current.token !== credential)
    session.current = {
      token: credential,
      version: session.current.version + 1,
    };
  return (
    <BillingPaymentsContent
      key={`${organization?.id || ''}:${userId}:${session.current.version}`}
      auth={{
        organizationId: organization?.id || '',
        userId,
        token: credential,
      }}
      organizationName={organization?.name || ''}
      projects={(organization?.projectsList ?? []).map(project => ({
        id: project.id,
        name: project.name,
      }))}
    />
  );
}

function BillingPaymentsContent({
  auth,
  organizationName,
  projects,
}: {
  auth: BillingAuth;
  organizationName: string;
  projects: UtilizationProject[];
}) {
  const canManage =
    useAccess([ConsoleAccess.organization.billing.manage]) === 'allowed';
  const [period, setPeriod] = useState(0);
  const [overview, setOverview] = useState<BillingOverview>();
  const [plans, setPlans] = useState<BillingPlan[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadingPlans, setLoadingPlans] = useState(true);
  const [billingNotSetUp, setBillingNotSetUp] = useState(false);
  const [overviewError, setOverviewError] = useState('');
  const [plansError, setPlansError] = useState('');
  const [reload, setReload] = useState(0);
  const [plansRevision, setPlansRevision] = useState(0);
  const [dialog, setDialog] = useState<BillingDialog>();
  const [sessionError, setSessionError] = useState('');
  const [sessionUrl, setSessionUrl] = useState<string>();
  const [busy, setBusy] = useState(false);
  const page = useRef<HTMLElement>(null);
  const launcher = useRef<HTMLElement | null>(null);
  const mounted = useRef(true);
  const attempt = useRef<string>();
  const dialogVersion = useRef(0);
  const submitting = useRef(false);
  const actions = overview?.supportedactionsList || [];
  const currentAccess = useRef({ canManage, actions });
  currentAccess.current = { canManage, actions };
  const allows = (action: string) => canManage && actions.includes(action);
  const canCheckout =
    allows('CHECKOUT') &&
    (!overview?.subscription ||
      overview.subscription.subscriptionstate === 'UNLINKED');
  const canUpdateSubscription = allows('SUBSCRIPTION_UPDATE');

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      dialogVersion.current++;
    };
  }, []);

  useEffect(() => {
    let active = true;
    setOverview(undefined);
    setOverviewError('');
    setBillingNotSetUp(false);
    if (!auth.organizationId || !auth.userId || !auth.token) {
      setLoading(false);
      setOverviewError(
        'Select an organization with valid authentication to view billing.',
      );
      return () => {
        active = false;
      };
    }
    setLoading(true);
    getBillingOverview(auth)
      .then(response => {
        if (!active) return;
        if (!response.getSuccess()) {
          if (response.getCode() === 404) setBillingNotSetUp(true);
          else
            setOverviewError(
              response.getError()?.getHumanmessage() ||
                'We couldn’t load your billing information. Please try again.',
            );
          return;
        }
        const data = response.getData();
        if (!data?.getSubscription()?.getPlan()) {
          setOverviewError(
            'We couldn’t load your billing information. Please try again.',
          );
          return;
        }
        setOverview(data.toObject());
      })
      .catch((error: ServiceError) => {
        if (active)
          setOverviewError(
            error.code === 7
              ? 'You don’t have permission to view billing for this organization.'
              : 'We couldn’t load your billing information. Please try again.',
          );
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [auth.organizationId, auth.userId, auth.token, reload]);

  useEffect(() => {
    let active = true;
    setPlans([]);
    setPlansError('');
    setLoadingPlans(true);
    if (!auth.organizationId || !auth.userId || !auth.token) {
      setLoadingPlans(false);
      setPlansError(
        'Select an organization with valid authentication to view packages.',
      );
      return;
    }
    listBillingPlans({
      auth,
      callback: (error, response) => {
        if (!active) return;
        setLoadingPlans(false);
        if (error || !response?.getSuccess()) {
          setPlansError(
            response?.getError()?.getHumanmessage() ||
              'We couldn’t load the available packages. Please try again.',
          );
          return;
        }
        setPlans(response.toObject().dataList);
      },
    });
    return () => {
      active = false;
    };
  }, [auth.organizationId, auth.userId, auth.token, plansRevision]);

  const openDialog = (target: BillingDialog) => {
    if (!allows(target.action)) return;
    launcher.current =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    dialogVersion.current++;
    attempt.current = undefined;
    submitting.current = false;
    setBusy(false);
    setSessionError('');
    setSessionUrl(undefined);
    setDialog(target);
  };
  const closeDialog = () => {
    dialogVersion.current++;
    attempt.current = undefined;
    submitting.current = false;
    setBusy(false);
    setDialog(undefined);
    setSessionUrl(undefined);
    requestAnimationFrame(() => {
      if (!mounted.current) return;
      if (
        launcher.current?.isConnected &&
        !launcher.current.matches(':disabled')
      )
        launcher.current.focus();
      else
        page.current
          ?.querySelector<HTMLElement>(
            '[role="tablist"] [role="tab"][aria-selected="true"]',
          )
          ?.focus();
    });
  };
  const continueHosted = async () => {
    if (!dialog || !allows(dialog.action) || submitting.current) return;
    const version = dialogVersion.current;
    submitting.current = true;
    setBusy(true);
    setSessionError('');
    try {
      attempt.current ??= crypto.randomUUID();
      let url: string | undefined;
      if (dialog.action === 'CHECKOUT') {
        const response = await createBillingCheckoutSession({
          auth,
          planSlug: dialog.plan.slug,
          billingInterval: 'monthly',
          idempotencyKey: attempt.current,
        });
        if (!response.getSuccess())
          throw new Error(
            response.getError()?.getHumanmessage() ||
              'Unable to start checkout. Please try again.',
          );
        url = response.getData()?.getUrl();
      } else {
        const response = await createBillingManagementSession({
          auth,
          action: dialog.action,
          idempotencyKey: attempt.current,
        });
        if (!response.getSuccess())
          throw new Error(
            response.getError()?.getHumanmessage() ||
              'Unable to open billing management. Please try again.',
          );
        url = response.getUrl();
      }
      if (
        !mounted.current ||
        version !== dialogVersion.current ||
        !currentAccess.current.canManage ||
        !currentAccess.current.actions.includes(dialog.action)
      )
        return;
      const destination = billingHttpsUrl(url);
      if (!destination)
        throw new Error('Unable to open the billing page. Please try again.');
      setSessionUrl(destination);
    } catch (error) {
      if (mounted.current && version === dialogVersion.current)
        setSessionError(
          error instanceof Error
            ? error.message
            : 'Unable to open the billing page. Please try again.',
        );
    } finally {
      if (mounted.current && version === dialogVersion.current) {
        submitting.current = false;
        setBusy(false);
      }
    }
  };
  return (
    <main
      ref={page}
      data-billing-page
      className="min-h-0 flex-1 overflow-auto bg-surface text-foreground"
    >
      <div className="flex min-h-full flex-col">
        <Helmet title="Billing and Payments" />
        <PageHeader
          className="border-b-0"
          contentClassName={pageContentBoundaryClassName}
          title="Billing and Payments"
          description={
            organizationName
              ? `Manage usage, payments, and packages for ${organizationName}.`
              : 'Manage usage, payments, and packages for your organization.'
          }
        />
        <div
          className={`${pageContentBoundaryClassName} flex min-h-0 flex-1 flex-col px-4 md:px-8`}
        >
          <Tab
            active="Billing"
            tabs={[
              {
                label: 'Billing',
                element: loading ? (
                  <div className="flex flex-1 items-center justify-center">
                    <PageLoading />
                  </div>
                ) : billingNotSetUp ? (
                  <EmptyState
                    title="Billing Not Set Up"
                    subtitle="Billing hasn’t been set up for this organization yet."
                  />
                ) : overviewError || !overview ? (
                  <EmptyState
                    title="Unable to Load Billing"
                    subtitle={overviewError || 'Please try again.'}
                    action="Retry"
                    onAction={() => setReload(value => value + 1)}
                  />
                ) : (
                  <div className="w-full min-w-0 py-4 md:py-8">
                    <Payments
                      overview={overview}
                      canUpdateMethod={allows('PAYMENT_METHOD_UPDATE')}
                      canManageBilling={allows('MANAGE_BILLING')}
                      onUpdateMethod={() =>
                        openDialog({ action: 'PAYMENT_METHOD_UPDATE' })
                      }
                      onManageBilling={() =>
                        openDialog({ action: 'MANAGE_BILLING' })
                      }
                    >
                      <PackageUsage
                        auth={auth}
                        period={period}
                        onPeriodChange={setPeriod}
                      />
                    </Payments>
                  </div>
                ),
              },
              {
                label: 'Invoices',
                element: (
                  <Invoices
                    auth={auth}
                    overview={overview}
                    canUpdateMethod={allows('PAYMENT_METHOD_UPDATE')}
                    onUpdateMethod={() =>
                      openDialog({ action: 'PAYMENT_METHOD_UPDATE' })
                    }
                  />
                ),
              },
              {
                label: 'Packages',
                element: (
                  <div className="flex w-full min-w-0 flex-1 flex-col py-4 md:py-8">
                    {plansError ? (
                      <EmptyState
                        title="Unable to Load Packages"
                        subtitle={plansError}
                        action="Retry"
                        onAction={() => setPlansRevision(value => value + 1)}
                      />
                    ) : loadingPlans ? (
                      <PageLoading />
                    ) : (
                      <Packages
                        plans={plans}
                        selected={overview?.subscription?.billingplanid}
                        canManage={canManage}
                        canCheckout={canCheckout}
                        canUpdateSubscription={canUpdateSubscription}
                        onSelect={plan => {
                          if (canUpdateSubscription)
                            openDialog({ action: 'SUBSCRIPTION_UPDATE' });
                          else if (canCheckout)
                            openDialog({ action: 'CHECKOUT', plan });
                        }}
                      />
                    )}
                  </div>
                ),
              },
              {
                label: 'Utilization',
                element: <Utilization projects={projects} period={period} />,
              },
            ]}
          />
        </div>
      </div>
      {dialog && (
        <HostedBillingDialog
          title={
            dialog.action === 'CHECKOUT'
              ? `Upgrade to ${dialog.plan.name}`
              : dialog.action === 'PAYMENT_METHOD_UPDATE'
                ? 'Update Payment Method'
                : dialog.action === 'SUBSCRIPTION_UPDATE'
                  ? 'Manage Subscription'
                  : 'Manage Billing'
          }
          description={
            dialog.action === 'CHECKOUT'
              ? `Review the ${dialog.plan.name} monthly plan for ${organizationName}.`
              : `Manage billing for ${organizationName} on the secure hosted page.`
          }
          error={sessionError}
          sessionUrl={sessionUrl}
          busy={busy}
          canContinue={allows(dialog.action)}
          onContinue={continueHosted}
          onClose={closeDialog}
        />
      )}
    </main>
  );
}
