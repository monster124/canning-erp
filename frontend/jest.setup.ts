import "@testing-library/jest-dom";

// ── jsdom не умеет EventSource (use-sse) ──
class MockEventSource {
  url: string;
  onopen: (() => void) | null = null;
  onmessage: ((event: { data: string }) => void) | null = null;
  onerror: (() => void) | null = null;
  close() {}
  addEventListener() {}
  removeEventListener() {}
  constructor(url: string) {
    this.url = url;
  }
}
(globalThis as any).EventSource = MockEventSource;

// ── jsdom не умеет indexedDB (offline-db) ──
const mockIDB = {
  open: () => ({
    onupgradeneeded: null,
    onsuccess: null,
    onerror: null,
  }),
};
(globalThis as any).indexedDB = mockIDB;

// ── BarcodeDetector API (barcode-scanner) ──
(globalThis as any).BarcodeDetector = class {
  static getSupportedFormats() {
    return Promise.resolve(["ean_13", "code_128", "qr_code"]);
  }
  detect() {
    return Promise.resolve([]);
  }
};

// ── Service Worker (register-sw) ──
(globalThis as any).navigator.serviceWorker = {
  register: jest.fn(() => Promise.resolve({})),
  ready: Promise.resolve({}),
};

// ── matchMedia (theme-provider) ──
Object.defineProperty(window, "matchMedia", {
  writable: true,
  value: jest.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: jest.fn(),
    removeListener: jest.fn(),
    addEventListener: jest.fn(),
    removeEventListener: jest.fn(),
    dispatchEvent: jest.fn(),
  })),
});