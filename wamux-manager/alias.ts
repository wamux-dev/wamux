import path from 'path';

// Path aliases shared by the Vite and Vitest configs. tsconfig.json carries
// its own copy for the type checker (Vite does not read TS paths).
export const alias = {
  '@': path.resolve(import.meta.dirname, './src'),
  '@components': path.resolve(import.meta.dirname, './src/components'),
  '@pages': path.resolve(import.meta.dirname, './src/pages'),
  '@services': path.resolve(import.meta.dirname, './src/services'),
  '@hooks': path.resolve(import.meta.dirname, './src/hooks'),
  '@store': path.resolve(import.meta.dirname, './src/store'),
  '@types': path.resolve(import.meta.dirname, './src/types'),
  '@utils': path.resolve(import.meta.dirname, './src/utils'),
  '@styles': path.resolve(import.meta.dirname, './src/styles'),
};
