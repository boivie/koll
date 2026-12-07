import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
import { TanStackRouterVite } from '@tanstack/router-plugin/vite';

// In dev, Vite serves the app and the Go server everything else. The server
// checks a cookie-authenticated change's Origin against its --public-url, so
// run it with --public-url http://localhost:5173 while developing here.
export default defineConfig({
  plugins: [
    // Each route's code loads when it is first visited, so the inbox a
    // phone opens first does not wait for the task view's markdown renderer.
    TanStackRouterVite({
      routesDirectory: './src/routes',
      autoCodeSplitting: true,
    }),
    react(),
    tailwindcss(),
  ],
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
      '/auth': 'http://localhost:8080',
      '/docs': 'http://localhost:8080',
    },
  },
});
