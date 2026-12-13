// React 19 requires this flag for act() in tests. Set once here (registered
// via vitest setupFiles) instead of repeating the global cast in every file.
(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }).IS_REACT_ACT_ENVIRONMENT =
  true;
