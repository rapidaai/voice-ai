import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { EndpointSideNav } from '../endpoint-side-nav';
import { typographyClassNames } from '@/app/components/ui/primitives/text';
import { Permission, type PermissionKey } from '@/access';
import { AuthContext } from '@/context/auth-context';

const renderEndpointSideNav = (
  initialEntry: string,
  permissions: PermissionKey[] = [
    Permission.ProjectObservabilityRead,
    Permission.ProjectResourcesUpdate,
    Permission.ProjectRuntimeInvoke,
  ],
) =>
  render(
    <MemoryRouter initialEntries={[initialEntry]}>
      <AuthContext.Provider
        value={
          {
            getCurrentOrganization: () => ({ rolesList: [] }),
            getCurrentProject: () => ({
              rolesList: [
                { permissionsList: permissions.map(key => ({ key })) },
              ],
            }),
          } as never
        }
      >
        <EndpointSideNav endpointId="endpoint-1" />
      </AuthContext.Provider>
    </MemoryRouter>,
  );

describe('EndpointSideNav', () => {
  beforeEach(() => {
    window.localStorage.clear();
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      value: jest.fn().mockReturnValue({
        matches: false,
        addEventListener: jest.fn(),
        removeEventListener: jest.fn(),
      }),
    });
  });

  it('matches the global sidebar surface and collapse control', () => {
    renderEndpointSideNav('/deployment/endpoint/endpoint-1/overview');

    const navigation = screen.getByLabelText('Endpoint actions');
    expect(navigation.parentElement).toHaveClass('bg-shell', 'text-foreground');
    expect(navigation.parentElement).toHaveStyle({ width: '13.5rem' });
    expect(navigation).toHaveClass(
      'app-side-nav',
      'bg-transparent!',
      'transform-none!',
      ...typographyClassNames['body-compact-01'].split(' '),
    );

    const toggle = screen.getByRole('button', {
      name: 'Collapse endpoint navigation',
    });
    expect(toggle).toHaveClass('cds--btn--ghost');
    expect(toggle).toHaveClass('app-side-navigation-collapse-control');
    expect(toggle.querySelector('svg')).toBeInTheDocument();
    expect(toggle).toHaveTextContent('Collapse');
  });

  it('keeps navigation and toggle icons visible in the collapsed rail', async () => {
    const user = userEvent.setup();
    renderEndpointSideNav('/deployment/endpoint/endpoint-1/logs');

    await user.click(
      screen.getByRole('button', {
        name: 'Collapse endpoint navigation',
      }),
    );

    const navigation = screen.getByLabelText('Endpoint actions');
    expect(navigation.parentElement).toHaveStyle({ width: '3rem' });
    expect(navigation).toHaveClass('transform-none!');
    expect(navigation).not.toHaveClass('translate-x-0!');
    expect(
      navigation.querySelector('.cds--side-nav__icon svg'),
    ).toBeInTheDocument();

    const toggle = screen.getByRole('button', {
      name: 'Expand endpoint navigation',
    });
    expect(toggle.querySelector('svg')).toBeInTheDocument();
    expect(toggle).toHaveTextContent('Expand');
    expect(
      JSON.parse(window.localStorage.getItem('rpd::__ui_sidenav')!),
    ).toEqual({ endpoint: false });
  });

  it('persists endpoint navigation independently from the other sidenavs', async () => {
    const user = userEvent.setup();
    window.localStorage.setItem(
      'rpd::__ui_sidenav',
      JSON.stringify({ main: false, assistant: true, endpoint: false }),
    );

    renderEndpointSideNav('/deployment/endpoint/endpoint-1/overview');

    expect(
      screen.getByRole('button', { name: 'Expand endpoint navigation' }),
    ).toBeInTheDocument();
    await user.click(
      screen.getByRole('button', { name: 'Expand endpoint navigation' }),
    );
    expect(
      screen.getByRole('button', { name: 'Collapse endpoint navigation' }),
    ).toBeInTheDocument();
    expect(
      JSON.parse(window.localStorage.getItem('rpd::__ui_sidenav')!),
    ).toEqual({ main: false, assistant: true, endpoint: true });
  });

  it('starts collapsed on a small viewport', () => {
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      value: jest.fn().mockReturnValue({
        matches: true,
        addEventListener: jest.fn(),
        removeEventListener: jest.fn(),
      }),
    });

    renderEndpointSideNav('/deployment/endpoint/endpoint-1/overview');

    const navigation = screen.getByLabelText('Endpoint actions');
    expect(navigation.parentElement).toHaveStyle({ width: '3rem' });
    expect(
      screen.getByRole('button', { name: 'Expand endpoint navigation' }),
    ).toBeInTheDocument();
  });

  it('reconciles a small viewport before attaching the media listener', async () => {
    const desktopMedia = {
      matches: false,
      addEventListener: jest.fn(),
      removeEventListener: jest.fn(),
    };
    const mobileMedia = {
      matches: true,
      addEventListener: jest.fn(),
      removeEventListener: jest.fn(),
    };
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      value: jest
        .fn()
        .mockReturnValueOnce(desktopMedia)
        .mockReturnValue(mobileMedia),
    });

    renderEndpointSideNav('/deployment/endpoint/endpoint-1/versions');

    await waitFor(() => {
      expect(
        screen.getByLabelText('Endpoint actions').parentElement,
      ).toHaveStyle({ width: '3rem' });
    });
  });

  it('hides endpoint actions that require additional project permissions', () => {
    renderEndpointSideNav('/deployment/endpoint/endpoint-1/overview', [
      Permission.ProjectResourcesRead,
    ]);

    expect(screen.getByText('Overview')).toBeInTheDocument();
    expect(screen.getByText('View all')).toBeInTheDocument();
    expect(screen.getByText('General')).toBeInTheDocument();
    expect(screen.queryByText('Logs')).not.toBeInTheDocument();
    expect(screen.queryByText('Add new version')).not.toBeInTheDocument();
    expect(screen.queryByText('Playground')).not.toBeInTheDocument();
  });
});
