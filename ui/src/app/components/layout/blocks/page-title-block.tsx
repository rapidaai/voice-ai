import type { HTMLAttributes } from 'react';
import { cn } from '@/utils';

import { typographyClassNames } from '@/app/components/ui/primitives';

export function PageTitleBlock({
  className,
  children,
  ...attributes
}: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      {...attributes}
      className={cn(
        `${typographyClassNames['body-02']} text-foreground`,
        className,
      )}
    >
      {children}
    </div>
  );
}
