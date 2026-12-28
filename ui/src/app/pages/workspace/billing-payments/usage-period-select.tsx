import { useId, useState } from 'react';
import { Dropdown } from '@/app/components/ui/primitives';

export function UsagePeriodSelect({
  value,
  onChange,
}: {
  value: number;
  onChange: (period: number) => void;
}) {
  const id = useId();
  const [today] = useState(() => new Date());
  const periods = Array.from({ length: 6 }, (_, offset) => ({
    value: offset,
    label: new Date(
      Date.UTC(today.getUTCFullYear(), today.getUTCMonth() - offset, 1),
    ).toLocaleDateString('en-US', {
      month: 'long',
      year: 'numeric',
      timeZone: 'UTC',
    }),
  }));
  return (
    <Dropdown
      id={`${id}-period`}
      autoAlign
      titleText="Usage Period"
      label="Select Month"
      hideLabel
      items={periods}
      itemToString={item => item?.label ?? ''}
      selectedItem={periods[value]}
      onChange={({ selectedItem }) => {
        if (selectedItem) onChange(selectedItem.value);
      }}
    />
  );
}
