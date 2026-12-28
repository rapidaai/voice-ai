import { Enterprise } from '@carbon/icons-react';
import { useLocation } from 'react-router-dom';
import { Access, ConsoleAccess } from '@/access';
import { SidebarIconWrapper } from './sidebar-icon-wrapper';
import { SidebarLabel } from './sidebar-label';
import { SidebarSimpleListItem } from './sidebar-simple-list-item';

export function OrganizationNavigation({ isLoading }: { isLoading?: boolean }) {
  const { pathname } = useLocation();
  return (
    <Access requirements={[ConsoleAccess.organization.read]}>
      <li>
        <SidebarSimpleListItem
          navigate="/organization"
          active={pathname === '/organization'}
          loading={isLoading}
        >
          <SidebarIconWrapper>
            <Enterprise size={16} />
          </SidebarIconWrapper>
          <SidebarLabel isLoading={isLoading}>Organization</SidebarLabel>
        </SidebarSimpleListItem>
      </li>
    </Access>
  );
}
