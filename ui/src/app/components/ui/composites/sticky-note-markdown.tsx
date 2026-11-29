import MarkdownPreview from '@uiw/react-markdown-preview';

type StickyNoteMarkdownProps = {
  source: string;
};

/** Agentflow sticky-note markdown with one shared expressive type hierarchy. */
export function StickyNoteMarkdown({ source }: StickyNoteMarkdownProps) {
  return (
    <MarkdownPreview
      source={source}
      className="!bg-transparent !text-foreground [&_*]:!text-foreground [&_.wmde-markdown]:!bg-transparent [&_.wmde-markdown]:!text-foreground [&_a]:!underline [&_code]:!bg-surface-inverse/10 [&_h1]:!mb-0 [&_h1]:!text-5xl [&_h1]:!font-bold [&_h1]:!leading-tight [&_h2]:!text-4xl [&_p]:!text-2xl [&_p]:!leading-9"
    />
  );
}
