import React from 'react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { SidebarNavigation } from '@/app/components/layout/navigation/sidebar';
import developmentConfig from '@/configs/config.development.json';
import { ThemeManifest } from '@/theme/types';

const theme = developmentConfig.theme as unknown as ThemeManifest;

let mockOpen = true;
let mockLocked = false;
let mockSetLocked = jest.fn();
let mockWorkspaceFeatures: Record<string, boolean> = { knowledge: false };
let mockRapidaLoading = false;
let mockRapidaLoadingType: string | undefined;

jest.mock('@/context/sidebar-context', () => ({
  useSidebar: () => ({
    open: mockOpen,
    locked: mockLocked,
    setOpen: jest.fn(),
    setLocked: mockSetLocked,
  }),
}));

jest.mock('@carbon/react', () => {
  const mockReact = jest.requireActual('react');
  return {
    Button: mockReact.forwardRef(
      ({ children, kind, ...props }: any, ref: any) => (
        <button ref={ref} data-design-system-button-kind={kind} {...props}>
          {children}
        </button>
      ),
    ),
  };
});

jest.mock('@/theme/theme-provider', () => ({
  useTheme: () => {
    const config = jest.requireActual('@/configs/config.development.json');
    return { resolvedMode: 'dark', theme: config.theme };
  },
}));

jest.mock('@/workspace', () => ({
  useWorkspace: () => ({ features: mockWorkspaceFeatures }),
}));

jest.mock('@/stores/app', () => ({
  useRapidaStore: () => ({
    loading: mockRapidaLoading,
    loadingType: mockRapidaLoadingType,
  }),
}));

jest.mock('@/app/components/ui/primitives/text', () => ({
  typographyClassNames: { 'label-01': 'label-01' },
  Text: ({
    children,
    isLoading,
  }: {
    children: React.ReactNode;
    isLoading?: boolean;
  }) => <span data-loading={String(Boolean(isLoading))}>{children}</span>,
}));

jest.mock('@/app/components/layout/navigation/sidebar/dashboard', () => ({
  Dashboard: () => null,
}));
jest.mock('@/app/components/layout/navigation/sidebar/deployment', () => ({
  Deployment: () => null,
}));
jest.mock('@/app/components/layout/navigation/sidebar/knowledge', () => ({
  Knowledge: () => <li data-testid="knowledge-item" />,
}));
jest.mock('@/app/components/layout/navigation/sidebar/observability', () => ({
  Observability: () => null,
}));
jest.mock('@/app/components/layout/navigation/sidebar/external-tools', () => ({
  ExternalTool: () => null,
}));
jest.mock('@/app/components/layout/navigation/sidebar/vault', () => ({
  Vault: () => null,
}));
jest.mock('@/app/components/layout/navigation/sidebar/organization', () => ({
  OrganizationNavigation: () => <li data-testid="organization-item" />,
}));

jest.mock('@/app/components/layout/navigation/sidebar/team', () => ({
  Team: () => null,
}));
jest.mock('@/app/components/layout/navigation/sidebar/project', () => ({
  Project: () => <li>Projects</li>,
}));
jest.mock('@/app/components/layout/navigation/sidebar/roles', () => ({
  Roles: () => <li>Roles & Permissions</li>,
}));
jest.mock(
  '@/app/components/layout/navigation/sidebar/billing-payments',
  () => ({
    BillingPayments: () => <li>Billing and Payments</li>,
  }),
);

jest.mock('@/app/components/ui/composites/coachmark', () => ({
  Coachmark: ({ actionLabel, children, onAction, open, title }: any) =>
    open ? (
      <section aria-label={`${title} coachmark`}>
        {children}
        <h2>{title}</h2>
        <button type="button" onClick={onAction}>
          {actionLabel}
        </button>
      </section>
    ) : (
      children
    ),
}));

describe('sidebar shell', () => {
  beforeEach(() => {
    mockOpen = true;
    mockLocked = false;
    mockSetLocked = jest.fn();
    mockWorkspaceFeatures = { knowledge: false };
    mockRapidaLoading = false;
    mockRapidaLoadingType = undefined;
  });

  it('uses the shared shell surface and aligned full logo when expanded', () => {
    const { container } = render(<SidebarNavigation />);

    expect(container.firstChild).toHaveClass(
      'bg-shell',
      'border-border-subtle',
    );
    expect(screen.getByAltText('Rapida AI')).toHaveAttribute(
      'src',
      theme.brand.logos?.full.dark,
    );
    expect(screen.getByAltText('Rapida AI').parentElement).toHaveClass(
      'justify-start',
    );
  });
  it('starts Manage with Projects then Organization and keeps billing after roles', () => {
    render(<SidebarNavigation />);
    const projects = screen.getByText('Projects');
    expect(projects.parentElement?.firstElementChild).toBe(projects);
    expect(projects.nextElementSibling).toBe(
      screen.getByTestId('organization-item'),
    );
    const roles = screen.getByText('Roles & Permissions');
    expect(roles.nextElementSibling).toHaveTextContent('Billing and Payments');
    expect(screen.getByText('Manage')).toBeInTheDocument();
  });

  it('uses the compact square logo centered in the collapsed rail', () => {
    mockOpen = false;

    render(<SidebarNavigation />);

    expect(screen.getByAltText('Rapida AI')).toHaveAttribute(
      'src',
      theme.brand.logos?.compact.dark,
    );
    expect(screen.getByAltText('Rapida AI')).toHaveClass('h-6', 'w-6');
    expect(screen.getByAltText('Rapida AI').parentElement).toHaveClass(
      'justify-center',
    );
  });

  it('uses the design-system ghost button to lock and unlock the sidebar', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    render(<SidebarNavigation />);

    const toggle = screen.getByRole('button', { name: 'Expand sidebar' });
    expect(toggle).toHaveAttribute('data-design-system-button-kind', 'ghost');

    await user.click(toggle);
    expect(mockSetLocked).toHaveBeenCalledWith(true);
  });

  it('renders optional knowledge navigation and passes loading state to sections', () => {
    mockWorkspaceFeatures = {};
    mockRapidaLoading = true;
    mockRapidaLoadingType = 'block';

    render(<SidebarNavigation />);

    expect(screen.getByTestId('knowledge-item')).toBeInTheDocument();
    expect(screen.getByText('Observability')).toHaveAttribute(
      'data-loading',
      'true',
    );
  });

  it('uses the locked state for the collapse action', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    mockLocked = true;

    render(<SidebarNavigation />);

    const toggle = screen.getByRole('button', { name: 'Collapse sidebar' });
    expect(toggle).toHaveTextContent('Collapse');

    await user.click(toggle);
    expect(mockSetLocked).toHaveBeenCalledWith(false);
  });

  it('shows role management without a console permission projection', () => {
    render(<SidebarNavigation />);
    expect(screen.getByText('Roles & Permissions')).toBeInTheDocument();
  });

  it('anchors separate tour steps to the navigation menu and sidebar control', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    const next = jest.fn();
    const view = render(
      <SidebarNavigation
        interfaceTour={{ step: 'navigation', next, dismiss: jest.fn() }}
      />,
    );

    expect(view.container.firstChild).toHaveStyle({ overflow: 'visible' });
    expect(
      screen.getByRole('region', {
        name: 'Explore the side navigation coachmark',
      }),
    ).toContainElement(
      view.container.querySelector('[data-coachmark-target="navigation"]'),
    );
    await user.click(screen.getByRole('button', { name: 'Next' }));
    expect(next).toHaveBeenCalledTimes(1);

    view.rerender(
      <SidebarNavigation
        interfaceTour={{ step: 'sidebar-toggle', next, dismiss: jest.fn() }}
      />,
    );

    expect(
      screen.getByRole('region', {
        name: 'Collapse or expand the side navigation coachmark',
      }),
    ).toContainElement(
      view.container.querySelector('[data-coachmark-target="sidebar-toggle"]'),
    );
    expect(
      screen.getByRole('button', { name: 'Expand sidebar' }),
    ).toBeVisible();
    await user.click(screen.getByRole('button', { name: 'Done' }));
    expect(next).toHaveBeenCalledTimes(2);
  });
});
