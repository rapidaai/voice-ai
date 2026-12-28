import {
  Criteria,
  GetOrganizationUsages,
  GetOrganizationUsagesRequest,
  GetOrganizationUsageSummary,
  GetOrganizationUsageSummaryRequest,
  type GetOrganizationUsageSummaryResponse,
  Paginate,
} from '@rapidaai/react';
import { withConnection } from './connection';

export type ListProjectUsagesParams = {
  projectId: string;
  page: number;
  pageSize: number;
  fromDate: string;
  toDate: string;
  auth: { organizationId: string; token: string; userId: string };
};

export type UsageTotal =
  GetOrganizationUsageSummaryResponse.AsObject['dataList'][number];
export type UsageSummaryParams = {
  projectId?: string;
  fromDate: string;
  toDate: string;
  auth: ListProjectUsagesParams['auth'];
};

export const getOrganizationUsageSummary = ({
  projectId,
  fromDate,
  toDate,
  auth,
}: UsageSummaryParams) => {
  const request = new GetOrganizationUsageSummaryRequest();
  const filters = [
    ['occurredAt', '>=', fromDate],
    ['occurredAt', '<', toDate],
  ];
  if (projectId) filters.push(['projectId', '=', projectId]);
  for (const [key, logic, value] of filters) {
    const criterion = new Criteria();
    criterion.setKey(key);
    criterion.setLogic(logic);
    criterion.setValue(value);
    request.addCriterias(criterion);
  }
  return withConnection(GetOrganizationUsageSummary)(request, {
    authorization: auth.token,
    'x-auth-id': auth.userId,
    'x-organization-id': auth.organizationId,
  });
};

export const listProjectUsages = ({
  projectId,
  page,
  pageSize,
  fromDate,
  toDate,
  auth,
}: ListProjectUsagesParams) => {
  const request = new GetOrganizationUsagesRequest();
  const paginate = new Paginate();
  paginate.setPage(page);
  paginate.setPagesize(pageSize);
  request.setPaginate(paginate);
  for (const [key, logic, value] of [
    ['projectId', '=', projectId],
    ['occurredAt', '>=', fromDate],
    ['occurredAt', '<', toDate],
  ]) {
    const criterion = new Criteria();
    criterion.setKey(key);
    criterion.setLogic(logic);
    criterion.setValue(value);
    request.addCriterias(criterion);
  }
  return withConnection(GetOrganizationUsages)(request, {
    authorization: auth.token,
    'x-auth-id': auth.userId,
    'x-organization-id': auth.organizationId,
  });
};
