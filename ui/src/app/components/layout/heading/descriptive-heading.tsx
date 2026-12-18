import { useId } from 'react';
import type { HTMLAttributes, ReactNode } from 'react';
import { cn } from '@/utils';

import { typographyClassNames } from '@/app/components/ui/primitives';

type HeadingLevel = 1 | 2 | 3 | 4 | 5 | 6;

interface DescriptiveHeadingProps extends HTMLAttributes<HTMLDivElement> {
  heading: ReactNode;
  info?: string;
  subheading?: ReactNode;
  level?: HeadingLevel;
  headingClassName?: string;
  infoClassName?: string;
  subheadingClassName?: string;
}

export function DescriptiveHeading({
  heading,
  info,
  subheading,
  level = 1,
  className,
  headingClassName,
  infoClassName,
  subheadingClassName,
  id,
  'aria-describedby': ariaDescribedBy,
  ...attributes
}: DescriptiveHeadingProps) {
  const generatedDescriptionId = useId();
  const descriptionId = subheading
    ? `${id ?? generatedDescriptionId}-description`
    : undefined;
  const HeadingTag = `h${level}` as const;

  return (
    <div
      {...attributes}
      aria-describedby={ariaDescribedBy ?? descriptionId}
      className={cn('flex flex-col py-2', className)}
      id={id}
    >
      <HeadingTag
        className={cn(
          `${typographyClassNames['heading-04']} text-foreground`,
          headingClassName,
        )}
      >
        {heading}
        {info && (
          <small
            className={cn(
              `${typographyClassNames['body-02']} ml-2 text-muted`,
              infoClassName,
            )}
          >
            ({info})
          </small>
        )}
      </HeadingTag>
      {subheading && (
        <p
          className={cn(
            `${typographyClassNames['body-01']} mt-2 text-muted`,
            subheadingClassName,
          )}
          id={descriptionId}
        >
          {subheading}
        </p>
      )}
    </div>
  );
}
