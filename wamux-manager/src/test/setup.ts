// React 19 requires this flag for act() in tests. Set once here (registered
// via vitest setupFiles) instead of repeating the global cast in every file.
(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }).IS_REACT_ACT_ENVIRONMENT =
  true;

// Vitest 5's jsdom environment cannot read jsdom 31 Blob bytes inside
// URL.createObjectURL. Tests never dereference object URLs, and tests that
// assert on creation override these themselves.
let objectUrlSeq = 0;
URL.createObjectURL = () => `blob:vitest-${++objectUrlSeq}`;
URL.revokeObjectURL = () => {};
