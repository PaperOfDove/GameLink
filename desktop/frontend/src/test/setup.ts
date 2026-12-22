import '@testing-library/jest-dom/vitest';

// jsdom 未实现的浏览器能力：为组件测试提供最小可用桩。
if (typeof Element !== 'undefined' && !Element.prototype.scrollIntoView) {
  Element.prototype.scrollIntoView = () => {};
}

if (typeof navigator !== 'undefined' && !navigator.clipboard) {
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: {
      writeText: async () => undefined,
      readText: async () => '',
    },
  });
}
