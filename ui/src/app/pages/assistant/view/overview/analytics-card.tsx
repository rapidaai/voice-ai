import type { ReactNode } from 'react';
import { cn } from '@/utils';
import { Text } from '@/app/components/ui/primitives/text';
import { Tile } from '@/app/components/ui/primitives/tile';

export interface AnalyticsCardProps {
  action?: ReactNode;
  children: ReactNode;
  className?: string;
  contentClassName?: string;
  density?: 'compact' | 'default';
  title: string;
}

/** Carbon tile structure shared by Assistant Overview analytics. */
export function AnalyticsCard({
  action,
  children,
  className,
  contentClassName,
  density = 'default',
  title,
}: AnalyticsCardProps) {
  return (
    <Tile
      className={cn(
        '!flex flex-col !rounded-none !bg-surface !p-0 border border-border-subtle',
        className,
      )}
    >
      <div
        className={cn(
          'flex shrink-0 items-center justify-between border-b border-border-subtle px-4',
          density === 'compact' ? 'h-10' : 'h-12',
        )}
      >
        <div className="min-w-0">
          <Text
            as="h3"
            className="truncate text-foreground"
            variant="heading-01"
          >
            {title}
          </Text>
        </div>
        {action && <div className="ml-4 shrink-0">{action}</div>}
      </div>
      <div
        className={cn('min-h-0 flex-1', density === 'compact' ? 'p-4' : 'p-6')}
      >
        <div className={cn('h-full min-h-0', contentClassName)}>{children}</div>
      </div>
    </Tile>
  );
}
