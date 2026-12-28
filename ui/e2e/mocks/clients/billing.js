const { Timestamp } = require('google-protobuf/google/protobuf/timestamp_pb');
const { fulfillGrpcWeb } = require('../grpc-web');

const previousWindow = global.window;
const previousSelf = global.self;
global.window = global;
global.self = global;
const {
  BillingDetails,
  BillingOverview,
  BillingPlan,
  BillingPlanQuota,
  BillingSubscription,
  CreateBillingManagementSessionResponse,
  CreateCheckoutSessionResponse,
  GetAllPlansResponse,
  GetBillingOverviewResponse,
  GetOrganizationUsagesRequest,
  GetOrganizationUsageSummaryRequest,
  GetOrganizationUsageSummaryResponse,
  GetUsagesResponse,
  Invoice,
  ListInvoicesRequest,
  ListInvoicesResponse,
  Money,
  OutstandingTotal,
  Paginated,
  PaymentMethodSummary,
  ProductUsage,
} = require('@rapidaai/react');
if (previousWindow === undefined) delete global.window;
else global.window = previousWindow;
if (previousSelf === undefined) delete global.self;
else global.self = previousSelf;

const billingRequests = new WeakMap();

function timestamp(value) {
  const result = new Timestamp();
  result.fromDate(new Date(value));
  return result;
}

function money(amount, currency = 'usd') {
  const result = new Money();
  result.setAmountminor(amount);
  result.setCurrency(currency);
  return result;
}

function buildPlans() {
  return [
    ['100', 'Launch', 0, 'STARTER', 0, 10],
    ['200', 'Scale', 50000, 'LIMITED', 200, 30],
    ['300', 'Grow', 200000, 'LIMITED', 1000, 90],
    ['400', 'Enterprise', 0, 'CUSTOM', 0, 0],
  ].map(([id, name, price, kind, concurrency, retention], index) => {
    const plan = new BillingPlan();
    plan.setId(id);
    plan.setName(name);
    plan.setSlug(name.toLowerCase());
    plan.setDescription(`${name} organization package.`);
    plan.setIsdefault(name === 'Launch');
    plan.setIsactive(true);
    plan.setSortorder(index);
    plan.setPricemonthly(price);
    plan.setPriceyearly(price * 12);
    plan.setCurrency('usd');
    plan.setQuotasList(
      [
        ['concurrent_sessions', kind, concurrency, 'count'],
        [
          'log_retention_days',
          name === 'Enterprise' ? 'CUSTOM' : 'LIMITED',
          retention,
          'days',
        ],
      ].map(([resource, allowanceKind, limit, unit], quotaIndex) => {
        const quota = new BillingPlanQuota();
        quota.setId(String(Number(id) + quotaIndex + 1));
        quota.setResourcetype(resource);
        quota.setAllowancekind(allowanceKind);
        quota.setQuotalimit(limit);
        quota.setUnit(unit);
        return quota;
      }),
    );
    return plan;
  });
}

function buildOverview(organizationId, plan) {
  const subscription = new BillingSubscription();
  subscription.setId('501');
  subscription.setOrganizationid(organizationId);
  subscription.setBillingplanid(plan.getId());
  subscription.setPlan(plan);
  subscription.setStatus('active');
  subscription.setSubscriptionstate('ACTIVE');
  subscription.setBillinginterval('monthly');
  subscription.setCurrentperiodstart(timestamp('2026-12-01T00:00:00Z'));
  subscription.setCurrentperiodend(timestamp('2027-01-01T00:00:00Z'));
  const contact = new BillingDetails();
  contact.setName('E2E User');
  contact.setEmail('e2e@example.test');
  const payment = new PaymentMethodSummary();
  payment.setType('CARD');
  payment.setBrand('Visa');
  payment.setLast4('4242');
  payment.setExpmonth(12);
  payment.setExpyear(2029);
  const outstanding = new OutstandingTotal();
  outstanding.setAmountremaining(money(123450));
  outstanding.setInvoicecount(2);
  const overview = new BillingOverview();
  overview.setSubscription(subscription);
  overview.setBillingdetails(contact);
  overview.setDefaultpaymentmethod(payment);
  overview.setPaymentstate('OK');
  overview.setUpcominginvoicestate('UNAVAILABLE');
  overview.setPaidthisyearList([money(900000), money(20000, 'eur')]);
  overview.setOutstandingList([outstanding]);
  overview.setSupportedactionsList([]);
  return overview;
}

function buildInvoices() {
  return Array.from({ length: 21 }, (_, index) => {
    const invoice = new Invoice();
    invoice.setId(String(800 + index));
    invoice.setNumber(`INV-2026-${String(21 - index).padStart(3, '0')}`);
    invoice.setStatus(index === 0 ? 'OPEN' : 'PAID');
    invoice.setPlanname('Scale');
    invoice.setPeriodstart(timestamp('2026-12-01T00:00:00Z'));
    invoice.setPeriodend(timestamp('2027-01-01T00:00:00Z'));
    invoice.setIssuedat(timestamp('2026-12-01T00:00:00Z'));
    invoice.setSubtotal(money(50000));
    invoice.setTotal(money(50000));
    invoice.setTaxstatus('UNAVAILABLE');
    return invoice;
  });
}

async function installBillingClientMock(page) {
  const records = [];
  billingRequests.set(page, records);
  const plans = buildPlans();
  const invoices = buildInvoices();
  for (const path of [
    '**/billing_api.BillingService/*',
    '**/billing_api.ProductUsageService/GetOrganizationUsages',
    '**/billing_api.ProductUsageService/GetOrganizationUsageSummary',
  ]) {
    await page.route(path, route => {
      const http = route.request();
      if (http.method() !== 'POST') return route.fallback();
      const headers = http.headers();
      if (headers['x-project-id'] !== undefined)
        throw new Error('Billing requests must omit the project header');
      if (!headers['x-organization-id'] || !headers['x-auth-id'])
        throw new Error(
          'Billing requests require organization and user identity',
        );
      const operation = http.url().split('/').pop();
      const record = {
        operation,
        organizationId: headers['x-organization-id'],
        userId: headers['x-auth-id'],
        projectId: headers['x-project-id'],
      };
      records.push(record);
      let response;
      if (operation === 'GetAllPlans') {
        response = new GetAllPlansResponse();
        response.setDataList(plans);
      } else if (operation === 'GetBillingOverview') {
        response = new GetBillingOverviewResponse();
        response.setData(buildOverview(record.organizationId, plans[1]));
      } else if (operation === 'GetOrganizationUsageSummary') {
        const body = http.postDataBuffer();
        if (!body || body.length < 5 || body[0] !== 0)
          throw new Error('Missing usage summary frame');
        const request = GetOrganizationUsageSummaryRequest.deserializeBinary(
          body.subarray(5, 5 + body.readUInt32BE(1)),
        );
        record.criteria = request
          .getCriteriasList()
          .map(item => item.toObject());
        const start = record.criteria.find(
          item => item.key === 'occurredAt' && item.logic === '>=',
        );
        const end = record.criteria.find(
          item => item.key === 'occurredAt' && item.logic === '<',
        );
        const project = record.criteria.find(item => item.key === 'projectId');
        if (!start || !end)
          throw new Error('Usage summary requires period bounds');
        response = new GetOrganizationUsageSummaryResponse();
        const total = response.addData();
        total.setProjectid(project?.value || '302');
        total.setUsagetype('stt_duration');
        total.setUnit('nanosecond');
        total.setTotal(
          new Date(start.value).getUTCMonth() === 11
            ? 190422000000000
            : 125000000000,
        );
        total.setEventcount(21);
        response.setUnmeasuredmeasuresList([
          'connected_minutes',
          'concurrent_sessions',
        ]);
      } else if (
        operation === 'ListInvoices' ||
        operation === 'GetOrganizationUsages'
      ) {
        const body = http.postDataBuffer();
        if (!body || body.length < 5 || body[0] !== 0)
          throw new Error('Missing billing gRPC data frame');
        const bytes = body.subarray(5, 5 + body.readUInt32BE(1));
        const request =
          operation === 'ListInvoices'
            ? ListInvoicesRequest.deserializeBinary(bytes)
            : GetOrganizationUsagesRequest.deserializeBinary(bytes);
        record.page = request.getPaginate()?.getPage() || 1;
        record.pageSize = request.getPaginate()?.getPagesize() || 10;
        record.criteria = request.getCriteriasList().map(item => ({
          key: item.getKey(),
          logic: item.getLogic(),
          value: item.getValue(),
        }));
        let rows;
        if (operation === 'ListInvoices') {
          response = new ListInvoicesResponse();
          rows = invoices.filter(invoice =>
            record.criteria.every(criterion => {
              if (criterion.key === 'number')
                return invoice
                  .getNumber()
                  .toLowerCase()
                  .includes(criterion.value.toLowerCase());
              if (criterion.key === 'status')
                return invoice.getStatus() === criterion.value;
              throw new Error(`Unexpected invoice filter: ${criterion.key}`);
            }),
          );
        } else {
          response = new GetUsagesResponse();
          const project = record.criteria.find(
            item => item.key === 'projectId',
          );
          const start = record.criteria.find(
            item => item.key === 'occurredAt' && item.logic === '>=',
          );
          const end = record.criteria.find(
            item => item.key === 'occurredAt' && item.logic === '<',
          );
          if (!project || project.logic !== '=' || !start || !end)
            throw new Error(
              'Usage requests require project and period criteria',
            );
          const usage = new ProductUsage();
          usage.setId('901');
          usage.setProjectid(project.value);
          usage.setUsagetype('speech_to_text');
          usage.setUsages(190422);
          usage.setUnit('second');
          usage.setOccurredat(timestamp(start.value));
          rows = [usage];
        }
        const paginated = new Paginated();
        paginated.setCurrentpage(record.page);
        paginated.setTotalitem(rows.length);
        response.setPaginated(paginated);
        response.setDataList(
          rows.slice(
            (record.page - 1) * record.pageSize,
            record.page * record.pageSize,
          ),
        );
      } else if (
        operation === 'CreateCheckoutSession' ||
        operation === 'CreateBillingManagementSession'
      ) {
        response =
          operation === 'CreateCheckoutSession'
            ? new CreateCheckoutSessionResponse()
            : new CreateBillingManagementSessionResponse();
        response.setCode(412);
        response.setSuccess(false);
        return fulfillGrpcWeb(route, Buffer.from(response.serializeBinary()));
      } else throw new Error(`Unexpected billing operation: ${operation}`);
      response.setCode(200);
      response.setSuccess(true);
      return fulfillGrpcWeb(route, Buffer.from(response.serializeBinary()));
    });
  }
}

module.exports = {
  installBillingClientMock,
  getBillingMockRequests: page => billingRequests.get(page) || [],
};
