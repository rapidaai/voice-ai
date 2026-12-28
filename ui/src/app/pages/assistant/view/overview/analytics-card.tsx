import type { ReactNode } from 'react';
import { cn } from '@/utils';
import { MetricCard } from '@/app/components/ui/composites/metric-card';

export interface AnalyticsCardProps {
  action?: ReactNode;
  children: ReactNode;
  className?: string;
  contentClassName?: string;
  density?: 'compact' | 'default';
  title: string;
}

/** Shared card surface with room for assistant charts and detail panels. */
export function AnalyticsCard({
  action,
  children,
  className,
  contentClassName,
  density = 'default',
  title,
}: AnalyticsCardProps) {
  return (
    <MetricCard
      label={title}
      action={action}
      className={className}
      contentClassName={cn('min-h-0', density === 'compact' ? 'p-4' : 'p-6')}
    >
      <div className={cn('h-full min-h-0', contentClassName)}>{children}</div>
    </MetricCard>
  );
}
