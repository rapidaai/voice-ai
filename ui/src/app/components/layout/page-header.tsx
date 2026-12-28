import {
  useEffect,
  useRef,
  useState,
  type HTMLAttributes,
  type ReactNode,
} from 'react';
import { Text } from '@/app/components/ui/primitives';
import { cn } from '@/utils';

type PageHeaderState = {
  isCollapsed: boolean;
};

export function PageHeaderStickyToolbar({
  children,
  className,
  ...attributes
}: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      {...attributes}
      data-page-header-sticky-toolbar
      className={cn('sticky top-10 z-10 shrink-0 bg-layer', className)}
    >
      {children}
    </div>
  );
}

interface PageHeaderProps {
  title: string;
  description?: string;
  titleStart?: ReactNode;
  contextualActions?: ReactNode;
  pageActions?: ReactNode | ((state: PageHeaderState) => ReactNode);
  className?: string;
  contentClassName?: string;
}

export function PageHeader({
  title,
  description,
  titleStart,
  contextualActions,
  pageActions,
  className,
  contentClassName,
}: PageHeaderProps) {
  const collapseSentinel = useRef<HTMLSpanElement>(null);
  const [isCollapsed, setIsCollapsed] = useState(false);
  const currentPageActions =
    typeof pageActions === 'function'
      ? pageActions({ isCollapsed })
      : pageActions;

  useEffect(() => {
    if (!collapseSentinel.current || !window.IntersectionObserver) return;

    const observer = new IntersectionObserver(([entry]) => {
      setIsCollapsed(!entry.isIntersecting);
    });
    observer.observe(collapseSentinel.current);
    return () => observer.disconnect();
  }, []);

  return (
    <>
      <header
        data-page-header
        className={cn(
          'relative shrink-0 border-b border-border-subtle bg-surface',
          className,
        )}
      >
        <div
          data-page-header-content
          className={cn('relative px-5 py-4 md:px-8', contentClassName)}
        >
          <div className="flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-2 text-foreground">
                {titleStart && (
                  <div data-page-header-icon className="shrink-0">
                    {titleStart}
                  </div>
                )}
                <Text
                  as="h1"
                  variant="page-heading"
                  className="min-w-0 break-words"
                >
                  {title}
                </Text>
                {contextualActions}
              </div>
              {description && (
                <Text
                  as="p"
                  className="mt-2 max-w-2xl text-helper"
                  variant="body-compact-01"
                >
                  {description}
                </Text>
              )}
            </div>
            {currentPageActions && !isCollapsed && (
              <div className="flex w-full shrink-0 flex-wrap items-center gap-2 md:w-auto md:justify-end">
                {currentPageActions}
              </div>
            )}
          </div>
          <span
            ref={collapseSentinel}
            aria-hidden="true"
            className="pointer-events-none absolute inset-x-0 bottom-0 h-px"
          />
        </div>
      </header>

      <div
        data-page-header-sticky
        data-stuck={isCollapsed}
        className="sticky top-0 z-20 h-0"
      >
        <div
          data-page-header-sticky-content
          className={cn(
            'h-10 border-b border-border-subtle bg-surface transition-[opacity,transform] duration-[240ms] ease-[cubic-bezier(0.2,0,0.38,0.9)] motion-reduce:transition-none',
            isCollapsed
              ? 'visible translate-y-0 opacity-100'
              : 'invisible pointer-events-none -translate-y-4 opacity-0',
          )}
        >
          <div
            data-page-header-sticky-container
            className={cn(
              'flex h-full items-center gap-4 px-5 md:px-8',
              contentClassName,
            )}
          >
            <div
              className={cn(
                'min-w-0 items-center gap-2 text-foreground',
                currentPageActions ? 'hidden md:flex' : 'flex',
              )}
            >
              {titleStart && (
                <div className="shrink-0 [&_svg]:h-5 [&_svg]:w-5">
                  {titleStart}
                </div>
              )}
              <Text variant="page-heading-compact" className="truncate">
                {title}
              </Text>
            </div>
            {currentPageActions && isCollapsed && (
              <div className="ml-auto flex w-full shrink-0 items-center gap-2 md:w-auto md:justify-end">
                {currentPageActions}
              </div>
            )}
          </div>
        </div>
      </div>
    </>
  );
}
