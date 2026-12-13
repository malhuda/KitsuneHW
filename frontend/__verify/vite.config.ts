import { defineConfig } from 'vite'

export default defineConfig({
  root: import.meta.dirname,
  ssr: { noExternal: true },
  build: {
    ssr: './entry.tsx',
    outDir: './out',
    emptyOutDir: true,
    target: 'node22',
    minify: false,
    rollupOptions: { external: ['react', 'react-dom', 'react-dom/server'] },
  },
})
