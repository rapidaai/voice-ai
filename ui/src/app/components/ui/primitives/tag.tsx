import { Close } from '@carbon/icons-react';
import { Tag as CarbonTag } from '@carbon/react';
import type { TagBaseProps } from '@carbon/react/es/components/Tag/Tag';
import type { ReactNode } from 'react';

const tagSize = 'md';

export interface TagProps extends Pick<TagBaseProps, 'type' | 'renderIcon'> {
  children: string | number;
}

export function Tag({ children, type = 'gray', renderIcon }: TagProps) {
  return (
    <CarbonTag size={tagSize} type={type} renderIcon={renderIcon}>
      {children}
    </CarbonTag>
  );
}

interface EditableTagProps {
  children: ReactNode;
  removeLabel: string;
  onRemove: () => void;
}

export function EditableTag({
  children,
  removeLabel,
  onRemove,
}: EditableTagProps) {
  return (
    <div
      className={`app-editable-tag cds--tag cds--tag--${tagSize} cds--layout--size-${tagSize} cds--tag--gray cds--tag--filter`}
    >
      <span className="relative inline-flex shrink-0 items-center gap-1">
        {children}
      </span>
      <button
        type="button"
        className="cds--tag__close-icon"
        aria-label={removeLabel}
        title={removeLabel}
        onClick={onRemove}
      >
        <Close size={16} />
      </button>
    </div>
  );
}
