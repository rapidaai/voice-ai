import {
  Tile,
  Toggletip,
  ToggletipButton,
  ToggletipContent,
} from '@/app/components/ui/primitives/carbon';
import { Information } from '@carbon/icons-react';
import type { BaseNodeCardProps } from '../types';

import { typographyClassNames } from '@/app/components/ui/primitives';

type ConditionNodeCardProps = BaseNodeCardProps & {
  outputRows: Array<{
    id: string;
    label: string;
    prefix: string;
  }>;
};

export function ConditionNodeCard({
  toolbar,
  handles,
  Icon,
  cardClass,
  node,
  validationPill,
  width,
  outputRows,
}: ConditionNodeCardProps) {
  return (
    <>
      {toolbar}
      {handles}
      <Tile className={cardClass} style={{ width }}>
        <div className="flex h-12 items-center gap-3 border-b border-border-subtle px-4 text-foreground ">
          <Icon size={18} className="shrink-0" />
          <div className="flex min-w-0 flex-1 items-center gap-2">
            <div
              className={`${typographyClassNames['heading-02']} min-w-0 truncate`}
            >
              {node.label || 'If / Else'}
            </div>
            {validationPill}
          </div>
        </div>
        <div className="flex h-12 items-center justify-between border-b border-border-subtle px-4 ">
          <div
            className={`${typographyClassNames['label-01']} flex items-center gap-1 uppercase text-muted`}
          >
            Condition
            <Toggletip align="right">
              <ToggletipButton label="Show information">
                <Information size={12} />
              </ToggletipButton>
              <ToggletipContent className="normal-case">
                outgoing paths evaluated by this condition.
              </ToggletipContent>
            </Toggletip>
          </div>
        </div>
        <div
          aria-label={`${node.label} conditions`}
          className="w-full min-w-0 overflow-hidden pb-4"
        >
          {outputRows.map(row => (
            <div
              key={`${node.id}-condition-row-${row.id}`}
              className={`${typographyClassNames['body-01']} flex h-10 w-full min-w-0 items-center gap-3 overflow-hidden px-7 py-0 text-foreground`}
            >
              <span
                className={`${typographyClassNames['label-01']} w-8 shrink-0 uppercase text-muted`}
              >
                {row.prefix}
              </span>
              <span
                className="block min-w-0 flex-1 overflow-hidden truncate whitespace-nowrap"
                title={row.label}
              >
                {row.label}
              </span>
            </div>
          ))}
        </div>
      </Tile>
    </>
  );
}
