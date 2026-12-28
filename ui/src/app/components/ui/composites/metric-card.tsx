import { useId, type ReactNode } from 'react';
import { Information } from '@carbon/icons-react';
import { pageCardSurfaceClassName } from '@/app/components/layout/page-content';
import { Text } from '@/app/components/ui/primitives';
import {
  SkeletonText,
  Toggletip,
  ToggletipButton,
  ToggletipContent,
} from '@/app/components/ui/primitives/carbon';
import { cn } from '@/utils';

export function MetricCard({
  label,
  description,
  value,
  valueLabel,
  unit,
  action,
  isLoading = false,
  children,
  className,
  contentClassName,
}: {
  label: string;
  description?: string;
  value?: string;
  valueLabel?: string;
  unit?: string;
  action?: ReactNode;
  isLoading?: boolean;
  children?: ReactNode;
  className?: string;
  contentClassName?: string;
}) {
  const id = useId();
  return (
    <article
      data-metric-card
      aria-labelledby={id}
      aria-busy={isLoading || undefined}
      className={cn(
        pageCardSurfaceClassName,
        'flex min-h-[156px] min-w-0 flex-col',
        className,
      )}
    >
      <header
        data-metric-card-header
        className="flex h-10 shrink-0 items-center justify-between gap-2 border-b border-border-subtle px-4"
      >
        <Text
          as="h2"
          id={id}
          variant="heading-compact-01"
          className="truncate text-foreground"
        >
          {label}
        </Text>
        {action ??
          (description && (
            <Toggletip align="bottom-end" autoAlign>
              <ToggletipButton label={`${label} information`}>
                <Information
                  aria-hidden="true"
                  className="text-muted"
                  size={16}
                />
              </ToggletipButton>
              <ToggletipContent>
                <Text as="p" variant="body-compact-01">
                  {description}
                </Text>
              </ToggletipContent>
            </Toggletip>
          ))}
      </header>
      <div
        data-metric-card-body
        className={cn(
          'flex min-h-[116px] flex-1 flex-col justify-between p-4',
          contentClassName,
        )}
      >
        {isLoading ? (
          <>
            <SkeletonText heading width="70%" className="!mb-0" />
            <SkeletonText width="80%" className="!mb-0" />
          </>
        ) : (
          <>
            {value !== undefined && (
              <div>
                {valueLabel && (
                  <Text as="p" variant="label-01" className="mb-2 text-muted">
                    {valueLabel}
                  </Text>
                )}
                <Text
                  as="p"
                  data-metric-card-value
                  variant="heading-05"
                  className="tabular-nums text-foreground"
                >
                  {value}
                  {unit && (
                    <Text variant="body-compact-02" className="ml-1 text-muted">
                      {unit}
                    </Text>
                  )}
                </Text>
              </div>
            )}
            {children}
          </>
        )}
      </div>
    </article>
  );
}
