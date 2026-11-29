import type { HTMLAttributes } from 'react';
import { cn } from '@/utils';
import { typographyClassNames } from '../primitives/text';

/** Read-only rich text with one shared Carbon body and inline-code hierarchy. */
export function RichTextContent({
  className,
  ...attributes
}: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        typographyClassNames['body-01'],
        'text-foreground [&_:is([data-link],a:link,a:visited,a:hover,a:active)]:text-current [&_:is([data-link],a:link,a:visited,a:hover,a:active):hover]:underline [&_:is(code,div[data-lang])]:font-mono [&_:is(code,div[data-lang])]:bg-surface-inverse/10 dark:[&_:is(code,div[data-lang])]:bg-surface/10 [&_:is(code,div[data-lang])]:rounded-[2px] [&_:is(code)]:p-0.5 [&_div[data-lang]]:p-2 [&_div[data-lang]]:overflow-auto [&_:is(p,ul,ol,dl,table,blockquote,div[data-lang],h4,h5,h6,hr):not(:first-child)]:mt-2 [&_:is(p,ul,ol,dl,table,blockquote,div[data-lang],h3,h4,h5,h6,hr):not(:last-child)]:mb-2 [&_:is(ul,ol)]:pl-5 [&_ul]:list-disc [&_ol]:list-decimal [&_:is(strong,h1,h2,h3,h4,h5,h6)]:font-semibold whitespace-pre-wrap break-words',
        className,
      )}
      {...attributes}
    />
  );
}
