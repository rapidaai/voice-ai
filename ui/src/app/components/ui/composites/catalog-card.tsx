import type { ReactNode } from 'react';
import {
  BaseCard,
  CardDescription,
  CardTitle,
} from '@/app/components/ui/primitives';
import { cn } from '@/utils';

interface CatalogCardProps {
  title: string;
  description: ReactNode;
  icon: ReactNode;
  headerActions?: ReactNode;
  status?: ReactNode;
  actions?: ReactNode;
  className?: string;
  'data-id'?: string;
}

export function CatalogCard({
  title,
  description,
  icon,
  headerActions,
  status,
  actions,
  className,
  'data-id': dataId,
}: CatalogCardProps) {
  return (
    <BaseCard
      className={cn('h-full min-w-0 p-4 md:p-5', className)}
      data-id={dataId}
    >
      <header className="flex items-start justify-between">
        <div className="flex items-center justify-center shrink-0 h-10 w-10 border border-border-subtle bg-layer">
          {icon}
        </div>
        {headerActions}
      </header>
      <div className="mt-3 min-w-0 flex-1">
        <CardTitle className="break-words normal-case">{title}</CardTitle>
        <CardDescription className="break-words">{description}</CardDescription>
      </div>
      <div className="flex items-center justify-between mt-4">
        <div className="min-w-0">{status}</div>
        <div className="flex shrink-0 items-center gap-1">{actions}</div>
      </div>
    </BaseCard>
  );
}
