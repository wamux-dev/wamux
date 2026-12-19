import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

import { alias } from './alias';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: { alias },
  server: {
    host: true,
    port: 5174,
    strictPort: true,
    cors: true,
  },
  optimizeDeps: {
    include: [
      'react',
      'react-dom',
      'react-router-dom',
      'lucide-react',
      'zustand',
    ],
  },
  build: {
    target: 'es2022',
    // Keep the vendor libraries in their own chunks so the initial download is
    // smaller and long-lived dependencies stay cached across app deploys.
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (!id.includes('node_modules')) return undefined;
          if (/[\\/]node_modules[\\/](react|react-dom|scheduler|react-router|react-router-dom)[\\/]/.test(id))
            return 'vendor-react';
          // Icons, uuid and date helpers are tiny per use and imported by single pages;
          // grouping them would put every page's icons in the startup chunk.
          if (/[\\/]node_modules[\\/](lucide-react|uuid)[\\/]/.test(id)) return undefined;
          // Split lightweight primitives (Slot/Label used by Button/Input on
          // public pages) from overlay primitives, which are only reachable
          // behind the lazy authenticated layout.
          if (id.includes('@radix-ui') || id.includes('@floating-ui')) {
            if (
              /@radix-ui[\\/]react-(dialog|dropdown-menu|menu|popper|dismissable-layer|focus-scope|portal|presence|roving-focus|focus-guards|remove-scroll)|@floating-ui/.test(
                id
              )
            ) {
              return 'vendor-radix-overlays';
            }
            return 'vendor-radix';
          }
          if (/[\\/]node_modules[\\/](react-hook-form|@hookform|zod)[\\/]/.test(id))
            return 'vendor-forms';
          return 'vendor';
        },
      },
    },
  },
});
