import { FC, PropsWithChildren } from 'react';
import { OptionsTile } from '@/app/components/ui/composites/carbon-options-tile';

interface AdvancedSettingsTileProps {
  summary: string;
  title: string;
}

export const AdvancedSettingsTile: FC<
  PropsWithChildren<AdvancedSettingsTileProps>
> = ({ children, summary, title }) => (
  <OptionsTile className="w-full" size="lg" summary={summary} title={title}>
    {children}
  </OptionsTile>
);
