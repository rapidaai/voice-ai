import React from 'react';
import { render, screen, waitFor } from '@testing-library/react';
import '@testing-library/jest-dom';

import { ListingPage } from '@/app/pages/activities/conversation-activities';
import { Permission, type PermissionKey } from '@/access';
import { AuthContext } from '@/context/auth-context';

const mockClear = jest.fn();
const mockGetMessages = jest.fn();

jest.mock('@/hooks/use-credential', () => ({
  useCredential: () => ['user-1', 'token-1', 'project-1'],
}));

jest.mock('@/stores/app', () => ({
  useRapidaStore: () => ({
    loading: false,
    showLoader: jest.fn(),
    hideLoader: jest.fn(),
  }),
}));

jest.mock('@/stores/activity/conversation-log.store', () => ({
  useConversationLogPageStore: () => ({
    clear: mockClear,
    getMessages: mockGetMessages,
    assistantMessages: [],
    columns: [],
    criteria: [],
    page: 1,
    pageSize: 20,
    totalCount: 0,
    setCriterias: jest.fn(),
    setPage: jest.fn(),
    setPageSize: jest.fn(),
    visibleColumn: jest.fn(),
  }),
}));

jest.mock('@/hooks/use-global-navigator', () => ({
  useGlobalNavigation: () => ({
    goToMessageTelemetry: jest.fn(),
    goToAssistantSession: jest.fn(),
  }),
}));

jest.mock('@/app/components/app-shell/helmet', () => ({
  Helmet: () => null,
}));

jest.mock('@/app/components/dialogs/activity/conversation-log-modal', () => ({
  ConversationLogDialog: () => null,
}));

jest.mock(
  '@/app/pages/activities/conversation-activities/conversation-query-search',
  () => ({ ConversationLogQuerySearch: () => null }),
);

const renderListing = (permissions: PermissionKey[]) =>
  render(
    <AuthContext.Provider
      value={
        {
          getCurrentOrganization: () => ({ rolesList: [] }),
          getCurrentProject: () => ({
            rolesList: [{ permissionsList: permissions.map(key => ({ key })) }],
          }),
        } as never
      }
    >
      <ListingPage />
    </AuthContext.Provider>,
  );

describe('Conversation log actions', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    mockGetMessages.mockImplementation(
      (_projectId, _token, _userId, _onError, onSuccess) => onSuccess([]),
    );
  });

  it('shows CSV export when conversation export is allowed', async () => {
    renderListing([
      Permission.ProjectConversationsRead,
      Permission.ProjectConversationsExport,
    ]);

    await waitFor(() => expect(mockGetMessages).toHaveBeenCalledTimes(1));
    expect(
      screen.getByRole('button', { name: 'Export as CSV' }),
    ).toBeInTheDocument();
  });

  it('hides CSV export for read-only conversation access', async () => {
    renderListing([Permission.ProjectConversationsRead]);

    await waitFor(() => expect(mockGetMessages).toHaveBeenCalledTimes(1));
    expect(
      screen.queryByRole('button', { name: 'Export as CSV' }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Refresh' })).toBeInTheDocument();
  });

  it('does not use observability export access for conversation CSV', async () => {
    renderListing([
      Permission.ProjectConversationsRead,
      Permission.ProjectObservabilityExport,
    ]);

    await waitFor(() => expect(mockGetMessages).toHaveBeenCalledTimes(1));
    expect(
      screen.queryByRole('button', { name: 'Export as CSV' }),
    ).not.toBeInTheDocument();
  });
});
