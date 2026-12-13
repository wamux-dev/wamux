import { defineConfig } from 'vitest/config';

import { alias } from './alias';

// Minimal Vitest setup: reuse the app's `@/*` aliases so a test imports the
// same specifiers the source does. A jsdom environment gives the few DOM globals
// (localStorage, window) a module like the auth store touches at import time.
export default defineConfig({
  resolve: { alias },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.{ts,tsx}'],
    setupFiles: ['./src/test/setup.ts'],
    // Opt-in via `bunx vitest run --coverage` (provider is a devDependency).
    coverage: {
      provider: 'v8',
      reporter: ['text', 'html'],
      reportsDirectory: './coverage',
    },
  },
});