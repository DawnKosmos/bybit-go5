import { defineConfig } from 'vite';
import tailwindcss from '@tailwindcss/vite';

// WHY relative base: the Go handler can embed the assets under any
// freely chosen base path without rebuilding the JS bundle (05).
export default defineConfig({
  base: './',
  plugins: [tailwindcss()],
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    target: 'es2022',
    sourcemap: false,
    rollupOptions: {
      output: {
        // Keep chart libraries in separate chunks: loaded only when
        // the Chart view is opened (05 lazy-loading contract).
        manualChunks(id: string) {
          if (id.includes('lightweight-charts')) return 'chart-core';
          if (id.includes('echarts') || id.includes('zrender')) return 'chart-heatmap';
          return undefined;
        },
      },
    },
  },
});
