import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { AssistantSideNav } from '../assistant-side-nav';
import { typographyClassNames } from '@/app/components/ui/primitives/text';
import { Permission, type PermissionKey } from '@/access';
import { AuthContext } from '@/context/auth-context';

const assistant = {
  hasAssistantprovidermodel: () => true,
  getPhonedeployment: () => ({}),
} as any;

const allAssistantPermissions: PermissionKey[] = [
  Permission.ProjectResourcesRead,
  Permission.ProjectResourcesCreate,
  Permission.ProjectResourcesUpdate,
  Permission.ProjectConversationsRead,
  Permission.ProjectDeploymentsRead,
  Permission.ProjectDeploymentsManage,
  Permission.ProjectRuntimeInvoke,
];

function renderNavigation({
  permissions = allAssistantPermissions,
  expanded = true,
  onToggle = jest.fn(),
  path = '/deployment/assistant/assistant-1',
}: {
  permissions?: PermissionKey[];
  expanded?: boolean;
  onToggle?: () => void;
  path?: string;
} = {}) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AuthContext.Provider
        value={
          {
            getCurrentOrganization: () => ({ rolesList: [] }),
            getCurrentProject: () => ({
              rolesList: [
                {
                  permissionsList: permissions.map(key => ({ key })),
                },
              ],
            }),
          } as never
        }
      >
        <AssistantSideNav
          assistantId="assistant-1"
          assistant={assistant}
          expanded={expanded}
          onToggle={onToggle}
        />
      </AuthContext.Provider>
    </MemoryRouter>,
  );
}

describe('AssistantSideNav', () => {
  beforeEach(() => {
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      value: jest.fn().mockReturnValue({
        matches: false,
        addEventListener: jest.fn(),
        removeEventListener: jest.fn(),
      }),
    });
  });

  it('renders playground links without a modal page overlay', () => {
    const { container } = renderNavigation({
      path: '/deployment/assistant/assistant-1/playground/chat',
    });

    expect(screen.getByRole('link', { name: 'Chat' })).toHaveAttribute(
      'href',
      '/deployment/assistant/assistant-1/playground/chat',
    );
    expect(screen.getByRole('link', { name: 'Phone call' })).toHaveAttribute(
      'href',
      '/deployment/assistant/assistant-1/playground/phone',
    );
    expect(container.querySelector('.cds--side-nav__overlay')).toBeNull();
  });

  it('matches the global sidebar surface and collapse control', async () => {
    const user = userEvent.setup();
    const onToggle = jest.fn();
    renderNavigation({ onToggle });

    const navigation = screen.getByLabelText('Assistant actions');
    expect(navigation.parentElement).toHaveClass('bg-shell', 'text-foreground');
    expect(navigation.parentElement).toHaveStyle({ width: '13.5rem' });
    expect(navigation).toHaveClass('app-side-nav', 'bg-transparent!');
    expect(navigation).toHaveClass(
      ...typographyClassNames['body-compact-01'].split(' '),
    );

    const toggle = screen.getByRole('button', {
      name: 'Collapse assistant navigation',
    });
    expect(toggle).toHaveClass('cds--btn--ghost');
    expect(toggle).toHaveClass('app-side-navigation-collapse-control');
    expect(toggle.querySelector('svg')).toBeInTheDocument();
    expect(toggle).toHaveTextContent('Collapse');

    await user.click(toggle);
    expect(onToggle).toHaveBeenCalledTimes(1);
  });

  it('keeps navigation and toggle icons visible in the collapsed rail', () => {
    renderNavigation({ expanded: false });

    const navigation = screen.getByLabelText('Assistant actions');
    expect(navigation.parentElement).toHaveStyle({ width: '3rem' });
    expect(navigation).toHaveClass('transform-none!');
    expect(navigation).not.toHaveClass('translate-x-0!');
    expect(
      navigation.querySelector('.cds--side-nav__icon svg'),
    ).toBeInTheDocument();

    const toggle = screen.getByRole('button', {
      name: 'Expand assistant navigation',
    });
    expect(toggle.querySelector('svg')).toBeInTheDocument();
    expect(toggle).toHaveTextContent('Expand');
  });

  it('hides create and specialized links when only resource read is granted', () => {
    renderNavigation({ permissions: [Permission.ProjectResourcesRead] });

    expect(screen.getByRole('link', { name: 'Overview' })).toBeInTheDocument();
    expect(screen.getAllByText('View all').length).toBeGreaterThan(0);
    expect(screen.queryByText('Add new version')).not.toBeInTheDocument();
    expect(
      screen.queryByRole('link', { name: 'Sessions' }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('link', { name: 'Chat' }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText('Deployment')).not.toBeInTheDocument();
    expect(screen.queryByText('Add SDK / API')).not.toBeInTheDocument();
  });
});
