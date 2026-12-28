import { render, screen } from '@testing-library/react';
import { TextInput } from '../form';

describe('TextInput validation descriptions', () => {
  it('keeps helper text as the description for a valid field', () => {
    render(
      <TextInput id="industry" labelText="Industry" helperText="Your sector" />,
    );
    expect(screen.getByRole('textbox')).toHaveAccessibleDescription(
      'Your sector',
    );
  });

  it('describes an unfocused invalid field and clears the error after correction', () => {
    const { rerender } = render(
      <TextInput
        id="industry"
        labelText="Industry"
        invalid
        invalidText="Enter an industry."
      />,
    );
    const input = screen.getByRole('textbox');
    expect(input).not.toHaveFocus();
    expect(input).toHaveAccessibleDescription('Enter an industry.');
    expect(input).toHaveAccessibleErrorMessage('Enter an industry.');

    rerender(
      <TextInput id="industry" labelText="Industry" helperText="Your sector" />,
    );
    expect(input).not.toHaveAttribute('aria-invalid');
    expect(input).toHaveAccessibleDescription('Your sector');
    expect(screen.queryByText('Enter an industry.')).not.toBeInTheDocument();
  });

  it('preserves an explicit description alongside an error', () => {
    render(
      <>
        <p id="industry-help">Used for your organization profile.</p>
        <TextInput
          id="industry"
          labelText="Industry"
          aria-describedby="industry-help"
          invalid
          invalidText="Enter an industry."
        />
      </>,
    );
    expect(screen.getByRole('textbox')).toHaveAccessibleDescription(
      'Used for your organization profile. Enter an industry.',
    );
  });

  it.each([{ disabled: true }, { readOnly: true }])(
    'does not reference a hidden error for %j',
    props => {
      render(
        <TextInput
          id="industry"
          labelText="Industry"
          invalid
          invalidText="Enter an industry."
          {...props}
        />,
      );
      expect(screen.getByRole('textbox')).not.toHaveAttribute(
        'aria-describedby',
      );
      expect(screen.queryByText('Enter an industry.')).not.toBeInTheDocument();
    },
  );
});
