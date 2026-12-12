import React from 'react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { AdvancedSettingsTile } from '../advanced-settings-tile';

describe('AdvancedSettingsTile', () => {
  beforeEach(() => {
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      value: jest.fn().mockReturnValue({
        matches: false,
        addEventListener: jest.fn(),
        removeEventListener: jest.fn(),
      }),
    });
  });

  it('uses the Carbon options tile collapsed by default', () => {
    render(
      <AdvancedSettingsTile
        title="Voice Activity Detection"
        summary="Detect speech start and silence."
      >
        <label htmlFor="advanced-value">Advanced value</label>
        <input id="advanced-value" />
      </AdvancedSettingsTile>,
    );

    expect(screen.getByText('Voice Activity Detection')).toHaveClass(
      'c4p--options-tile__title',
    );
    expect(
      screen.getByText('Detect speech start and silence.'),
    ).toBeInTheDocument();
    expect(
      screen.getByTestId('options-tile-header').closest('details'),
    ).not.toHaveAttribute('open');
  });

  it('preserves an edited value when collapsed and reopened', async () => {
    const user = userEvent.setup({ writeToClipboard: false });
    render(
      <AdvancedSettingsTile
        title="Voice Activity Detection"
        summary="Detect speech start and silence."
      >
        <label htmlFor="advanced-value">Advanced value</label>
        <input id="advanced-value" />
      </AdvancedSettingsTile>,
    );

    const header = screen.getByTestId('options-tile-header');
    const details = header.closest('details');

    await user.click(header);
    expect(details).toHaveAttribute('open');

    await user.type(screen.getByLabelText('Advanced value'), 'retained');
    await user.click(header);
    expect(details).not.toHaveAttribute('open');

    await user.click(header);
    expect(screen.getByLabelText('Advanced value')).toHaveValue('retained');
  });
});
