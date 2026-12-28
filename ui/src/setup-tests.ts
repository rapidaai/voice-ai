// jest-dom adds custom jest matchers for asserting on DOM nodes.
// allows you to do things like:
// expect(element).toHaveTextContent(/react/i)
// learn more: https://github.com/testing-library/jest-dom
import '@testing-library/jest-dom';
import 'jest-styled-components';

// JSDOM does not implement scrolling.
HTMLElement.prototype.scrollIntoView = jest.fn();

class ResizeObserverMock {
  observe() {}
  unobserve() {}
  disconnect() {}
}

const resizeObserver = (globalThis as any).ResizeObserver || ResizeObserverMock;

// Carbon components may resolve ResizeObserver from either global or window.
(globalThis as any).ResizeObserver = resizeObserver;
if (typeof window !== 'undefined') {
  (window as any).ResizeObserver = resizeObserver;
}

const clipboardDescriptor = Object.getOwnPropertyDescriptor(
  navigator,
  'clipboard',
);

afterEach(() => {
  if (clipboardDescriptor) {
    Object.defineProperty(navigator, 'clipboard', clipboardDescriptor);
    return;
  }

  Reflect.deleteProperty(navigator, 'clipboard');
});
