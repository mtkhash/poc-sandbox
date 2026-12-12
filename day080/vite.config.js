import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// ページごとに別々に束ねる（共有の束に three 全体が入ると、ページごとの JS の量を比べられないため）
// PAGE=three npx vite build → dist/three/
const page = process.env.PAGE ?? 'index';
export default defineConfig({
  plugins: [react()],
  base: `/${page}/`,
  build: {
    outDir: `dist/${page}`,
    rollupOptions: { input: { [page]: `${page}.html` } },
  },
});
