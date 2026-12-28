// Opt-in geometry for Carbon floating controls. Browser tests own layout checks.
const elementBounds = HTMLElement.prototype.getBoundingClientRect;
let bounds: jest.SpyInstance;
let viewportWidth: jest.SpyInstance;
let viewportHeight: jest.SpyInstance;

beforeEach(() => {
  viewportWidth = jest
    .spyOn(document.documentElement, 'clientWidth', 'get')
    .mockImplementation(() => window.innerWidth);
  viewportHeight = jest
    .spyOn(document.documentElement, 'clientHeight', 'get')
    .mockImplementation(() => window.innerHeight);
  bounds = jest
    .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
    .mockImplementation(function (this: HTMLElement) {
      if (this === document.documentElement)
        return DOMRect.fromRect({
          width: window.innerWidth,
          height: window.innerHeight,
        });
      if (this.closest('.cds--popover-container, .cds--list-box'))
        return DOMRect.fromRect({ x: 16, y: 16, width: 200, height: 40 });
      return elementBounds.call(this);
    });
});

afterEach(() => {
  bounds.mockRestore();
  viewportWidth.mockRestore();
  viewportHeight.mockRestore();
});

export {};
