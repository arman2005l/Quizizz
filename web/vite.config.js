import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig({
  plugins: [svelte()],
  server: {
    proxy: {
      '/api': process.env.VITE_API_TARGET || 'http://127.0.0.1:8080',
      '/healthz': process.env.VITE_API_TARGET || 'http://127.0.0.1:8080',
      '/readyz': process.env.VITE_API_TARGET || 'http://127.0.0.1:8080',
    },
  },
});
