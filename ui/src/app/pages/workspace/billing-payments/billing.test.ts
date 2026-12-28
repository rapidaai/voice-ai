import {
  formatUsageTotal,
  formatBillingAmount,
  formatBillingDate,
  formatPackageAllowance,
} from './billing';

describe('billing display values', () => {
  it('preserves known zero amounts and currency-specific minor units', () => {
    expect(formatBillingAmount({ amountminor: 0, currency: 'usd' })).toMatch(
      /USD\s0\.00/,
    );
    expect(formatBillingAmount({ amountminor: 125, currency: 'jpy' })).toMatch(
      /JPY\s125/,
    );
    expect(formatBillingAmount({ amountminor: 125, currency: 'usd' })).toMatch(
      /USD\s1\.25/,
    );
  });

  it('does not display unknown values as zero', () => {
    expect(formatBillingAmount()).toBe('Unavailable');
    expect(
      formatBillingAmount({
        amountminor: Number.MAX_SAFE_INTEGER + 1,
        currency: 'usd',
      }),
    ).toBe('Unavailable');
    expect(formatBillingDate()).toBe('Unavailable');
    expect(formatPackageAllowance()).toBe('Unavailable');
    expect(
      formatPackageAllowance({
        id: '1',
        resourcetype: 'minutes',
        quotalimit: 0,
        unit: 'minute',
        allowancekind: 'STARTER',
      }),
    ).toBe('Starter');
  });
});

it('formats measured durations without describing them as connected call minutes', () => {
  expect(formatUsageTotal({ total: 1430489042, unit: 'nanosecond' })).toEqual({
    value: '1.43',
    unit: 'seconds',
  });
  expect(formatUsageTotal({ total: 1, unit: 'nanosecond' })).toEqual({
    value: '<0.001',
    unit: 'seconds',
  });
  expect(formatUsageTotal({ total: 200, unit: 'token' })).toEqual({
    value: '200',
    unit: 'token',
  });
});
