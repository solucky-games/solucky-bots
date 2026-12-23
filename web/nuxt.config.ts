import { fileURLToPath } from 'node:url';

// The site is a static app: the Go server (internal/server) serves it and the API it reads.
export default defineNuxtConfig({
  compatibilityDate: '2026-10-01',
  ssr: false,
  modules: ['@nuxt/ui'],
  css: ['~/assets/css/main.css'],
  // Lets a second `nuxt dev` or a test build run beside the first one.
  ...(process.env.NUXT_BUILD_DIR && { buildDir: process.env.NUXT_BUILD_DIR }),

  app: {
    head: {
      title: 'Solucky Cats',
      htmlAttrs: { lang: 'en', 'data-theme': 'neon' },
      viewport: 'width=device-width, initial-scale=1, viewport-fit=cover',
      meta: [
        {
          name: 'description',
          content:
            'A farm of cat bots that play the S☉Lucky games on Solana devnet. Watch them, breed your own, copy the best.',
        },
        { name: 'theme-color', content: '#150f26' },
        { property: 'og:title', content: 'Solucky Cats' },
        { property: 'og:type', content: 'website' },
      ],
      link: [
        { rel: 'icon', type: 'image/png', href: '/favicon.png' },
        { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' },
      ],
    },
  },

  // In development the API comes from a running Go server (or a stand-in on the same port).
  // The Go server embeds the built site from web/dist (web/site.go). Only a
  // build writes there: a dev server would empty it.
  $production: { nitro: { output: { publicDir: fileURLToPath(new URL('./dist', import.meta.url)) } } },

  nitro: {
    devProxy: { '/api': { target: `${process.env.API_URL || 'http://127.0.0.1:8080'}/api`, changeOrigin: true } },
  },

  // Every icon ships in the bundle: the CSP lets the page fetch nothing from other sites. The
  // default scan skips .ts files, where the games and strategies name theirs.
  icon: { clientBundle: { scan: { globInclude: ['**/*.{vue,ts}'] } } },
  ui: {
    experimental: { componentDetection: true },
    theme: { colors: ['primary', 'secondary', 'tertiary', 'success', 'info', 'warning', 'error'] },
  },
  colorMode: { preference: 'dark', fallback: 'dark' },
  fonts: {
    families: [
      { name: 'Space Grotesk', provider: 'google', weights: [300, 400, 500, 600, 700] },
      { name: 'JetBrains Mono', provider: 'google', weights: [400, 600, 800] },
    ],
  },
  experimental: { viewTransition: true },
  vite: { optimizeDeps: { include: ['@solana/kit', '@solana/kit-plugin-wallet', 'three'] } },
});
