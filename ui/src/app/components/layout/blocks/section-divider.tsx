import type { HTMLAttributes } from 'react';
import { cn } from '@/utils';

import { typographyClassNames } from '@/app/components/ui/primitives';

interface SectionDividerProps extends HTMLAttributes<HTMLDivElement> {
  label: string;
}

export function SectionDivider({
  label,
  className,
  ...attributes
}: SectionDividerProps) {
  return (
    <div
      {...attributes}
      className={cn('flex items-center gap-3', className)}
      role="separator"
    >
      <span
        className={`${typographyClassNames['label-01']} whitespace-nowrap uppercase text-muted`}
      >
        {label}
      </span>
      <div className="h-px flex-1 bg-border-subtle" />
    </div>
  );
}
