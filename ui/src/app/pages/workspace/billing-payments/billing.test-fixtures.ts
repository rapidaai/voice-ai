import type {
  BillingInvoice,
  BillingOverview,
  BillingPlan,
} from '@/clients/billing.client';

export const launchPlan: BillingPlan = {
  id: '100',
  name: 'Launch',
  slug: 'launch',
  description: 'Published Launch description',
  isdefault: true,
  isactive: true,
  sortorder: 1,
  pricemonthly: 0,
  priceyearly: 0,
  currency: 'usd',
  quotasList: [
    {
      id: '101',
      resourcetype: 'concurrent_sessions',
      quotalimit: 0,
      allowancekind: 'STARTER',
      unit: 'count',
    },
    {
      id: '102',
      resourcetype: 'log_retention_days',
      quotalimit: 10,
      allowancekind: 'LIMITED',
      unit: 'day',
    },
  ],
};
export const scalePlan: BillingPlan = {
  ...launchPlan,
  id: '200',
  name: 'Scale',
  slug: 'scale',
  isdefault: false,
  sortorder: 2,
  pricemonthly: 50000,
};
export const billingOverview: BillingOverview = {
  subscription: {
    id: '10',
    organizationid: '1',
    billingplanid: launchPlan.id,
    status: 'ACTIVE',
    billinginterval: 'monthly',
    subscriptionstate: 'UNLINKED',
    cancelatperiodend: false,
    addonsList: [],
    plan: launchPlan,
  },
  paymentstate: 'NONE',
  actionurl: '',
  upcominginvoicestate: 'UNAVAILABLE',
  paidthisyearList: [
    { amountminor: 900000, currency: 'usd' },
    { amountminor: 20000, currency: 'eur' },
  ],
  outstandingList: [
    {
      amountremaining: { amountminor: 12300, currency: 'usd' },
      invoicecount: 2,
      paymentfailedcount: 0,
    },
  ],
  meteredchargesenabled: false,
  supportedactionsList: [],
  billingdetails: {
    name: 'Finance Team',
    email: 'finance@example.com',
    phone: '+1 212 555 0100',
    taxidsList: [],
  },
};
export const billingInvoice: BillingInvoice = {
  id: '1',
  number: 'INV-001',
  status: 'PAID',
  planname: 'Scale',
  issuedat: { seconds: 1735689600, nanos: 0 },
  subtotal: { amountminor: 50000, currency: 'usd' },
  total: { amountminor: 50000, currency: 'usd' },
  taxstatus: 'UNAVAILABLE',
  hostedinvoiceurl: '',
  invoicepdfurl: 'https://billing.example.com/invoice.pdf',
};
