import {
  CreateBillingManagementSession,
  CreateBillingManagementSessionRequest,
  CreateCheckoutSession,
  CreateCheckoutSessionRequest,
  Criteria,
  GetAllPlans,
  GetBillingOverview,
  GetBillingOverviewRequest,
  ListInvoices,
  ListInvoicesRequest,
  Paginate,
} from '@rapidaai/react';
import type {
  GetAllPlansResponse,
  GetBillingOverviewResponse,
  ListInvoicesResponse,
  ServiceError,
} from '@rapidaai/react';
import { withConnection } from './connection';

export type BillingAuth = {
  organizationId: string;
  token: string;
  userId: string;
};
export type BillingPlan = GetAllPlansResponse.AsObject['dataList'][number];
export type BillingOverview = NonNullable<
  GetBillingOverviewResponse.AsObject['data']
>;
export type BillingInvoice = ListInvoicesResponse.AsObject['dataList'][number];
export type BillingMoney = NonNullable<BillingInvoice['total']>;
export type BillingManagementAction =
  | 'MANAGE_BILLING'
  | 'PAYMENT_METHOD_UPDATE'
  | 'SUBSCRIPTION_UPDATE'
  | 'SUBSCRIPTION_CANCEL'
  | 'BILLING_DETAILS_UPDATE';
export type InvoiceFilters = {
  number?: string;
  planName?: string;
  status?: string;
  issuedFrom?: string;
  issuedBefore?: string;
};

const billingMetadata = ({ organizationId, token, userId }: BillingAuth) => ({
  authorization: token,
  'x-auth-id': userId,
  'x-organization-id': organizationId,
});

export const listBillingPlans = ({
  auth,
  callback,
}: {
  auth: BillingAuth;
  callback: (
    error: ServiceError | null,
    response: GetAllPlansResponse | null,
  ) => void;
}): void => {
  withConnection(GetAllPlans)(billingMetadata(auth), callback);
};

export const getBillingOverview = (auth: BillingAuth) =>
  withConnection(GetBillingOverview)(
    new GetBillingOverviewRequest(),
    billingMetadata(auth),
  );

export const listBillingInvoices = ({
  auth,
  page,
  pageSize,
  filters = {},
}: {
  auth: BillingAuth;
  page: number;
  pageSize: number;
  filters?: InvoiceFilters;
}) => {
  const request = new ListInvoicesRequest();
  const paginate = new Paginate();
  paginate.setPage(page);
  paginate.setPagesize(pageSize);
  request.setPaginate(paginate);
  for (const [key, logic, value] of [
    ['number', 'contains', filters.number?.trim()],
    ['planName', 'contains', filters.planName?.trim()],
    ['status', '=', filters.status],
    ['issuedAt', '>=', filters.issuedFrom],
    ['issuedAt', '<', filters.issuedBefore],
  ]) {
    if (!value) continue;
    const criterion = new Criteria();
    criterion.setKey(key!);
    criterion.setLogic(logic!);
    criterion.setValue(value);
    request.addCriterias(criterion);
  }
  return withConnection(ListInvoices)(request, billingMetadata(auth));
};

export const billingHttpsUrl = (value?: string): string | undefined => {
  if (!value) return undefined;
  try {
    const url = new URL(value);
    return url.protocol === 'https:' && !url.username && !url.password
      ? url.href
      : undefined;
  } catch {
    return undefined;
  }
};

export const createBillingCheckoutSession = ({
  auth,
  planSlug,
  billingInterval,
  idempotencyKey,
}: {
  auth: BillingAuth;
  planSlug: string;
  billingInterval: 'monthly' | 'yearly';
  idempotencyKey: string;
}) => {
  const request = new CreateCheckoutSessionRequest();
  request.setPlanslug(planSlug);
  request.setBillinginterval(billingInterval);
  request.setIdempotencykey(idempotencyKey);
  return withConnection(CreateCheckoutSession)(request, billingMetadata(auth));
};

export const createBillingManagementSession = ({
  auth,
  action,
  idempotencyKey,
}: {
  auth: BillingAuth;
  action: BillingManagementAction;
  idempotencyKey: string;
}) => {
  const request = new CreateBillingManagementSessionRequest();
  request.setAction(action);
  request.setIdempotencykey(idempotencyKey);
  return withConnection(CreateBillingManagementSession)(
    request,
    billingMetadata(auth),
  );
};
