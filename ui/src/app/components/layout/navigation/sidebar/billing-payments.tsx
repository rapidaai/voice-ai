import { Wallet } from '@carbon/icons-react';
import { useLocation } from 'react-router-dom';
import { Access, ConsoleAccess } from '@/access';
import { SidebarIconWrapper } from './sidebar-icon-wrapper';
import { SidebarLabel } from './sidebar-label';
import { SidebarSimpleListItem } from './sidebar-simple-list-item';

export function BillingPayments({ isLoading }: { isLoading?: boolean }) {
  const { pathname } = useLocation();
  return (
    <Access requirements={[ConsoleAccess.organization.billing.read]}>
      <li>
        <SidebarSimpleListItem
          navigate="/organization/billing"
          active={pathname === '/organization/billing'}
          loading={isLoading}
        >
          <SidebarIconWrapper>
            <Wallet size={16} />
          </SidebarIconWrapper>
          <SidebarLabel isLoading={isLoading}>
            Billing and Payments
          </SidebarLabel>
        </SidebarSimpleListItem>
      </li>
    </Access>
  );
}
