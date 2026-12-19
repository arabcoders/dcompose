import { defineNuxtConfig } from 'nuxt/config'
import { writeFile } from 'node:fs/promises'
import process from 'node:process'
import type { IncomingMessage } from 'node:http'
import { join } from 'node:path'
import type { Duplex } from 'node:stream'
import type { Buffer } from 'node:buffer'
import type { HttpServer } from 'vite'
import { apiProxyTarget } from './api-proxy'
import { readChangelog } from './scripts/changelog'

const apiUrl = process.env.NUXT_API_URL
const repository = URL.parse(process.env.DCOMPOSE_BUILD_REPO_URL ?? '')
const repoUrl =
  repository && ['https:', 'http:'].includes(repository.protocol)
    ? `${repository.origin}${repository.pathname}`.replace(/\/+$/, '')
    : 'https://github.com/arabcoders/dcompose'
let devServer: HttpServer | undefined

export default defineNuxtConfig({
  ssr: false,
  sourcemap: false,
  devtools: { enabled: false },
  devServer: { port: 8082, host: '0.0.0.0' },
  colorMode: { preference: 'dark', fallback: 'dark', classSuffix: '' },
  icon: {
    provider: 'none',
    fallbackToApi: false,
    clientBundle: {
      scan: { globInclude: ['app/**/*.{vue,ts}', 'node_modules/@nuxt/ui/dist/shared/ui*.mjs'] },
    },
  },
  runtimeConfig: {
    public: {
      domain: '',
      repoUrl,
      version: 'dev',
      commitSha: 'unknown',
      buildDate: 'unknown',
      branch: 'unknown',
    },
  },
  app: {
    buildAssetsDir: 'assets',
    head: {
      meta: [
        { charset: 'utf-8' },
        { name: 'viewport', content: 'width=device-width, initial-scale=1.0, viewport-fit=cover' },
        { name: 'theme-color', content: '#000000' },
      ],
      link: [
        { rel: 'icon', type: 'image/png', href: '/favicon.png' },
        { rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' },
        { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' },
      ],
    },
    pageTransition: { name: 'page', mode: 'out-in' },
  },
  css: ['~/assets/css/tailwind.css'],
  modules: [
    './modules/themes/module',
    '@nuxt/ui',
    '@pinia/nuxt',
    '@nuxt/eslint',
    (_, nuxt) => {
      nuxt.options.app.head.meta ??= []
      nuxt.options.app.head.meta.push({ name: 'dcompose-build', content: nuxt.options.buildId })
    },
  ],
  hooks: {
    'nitro:config'(config) {
      if (config.dev) {
        const history = readChangelog()
        config.devHandlers = [
          ...(config.devHandlers ?? []),
          { route: '/CHANGELOG.json', handler: () => history },
        ]
      }
    },
    'nitro:build:public-assets'(nitro) {
      return writeFile(
        join(nitro.options.output.publicDir, 'CHANGELOG.json'),
        `${JSON.stringify(readChangelog())}\n`,
      )
    },
    listen(server) {
      devServer = server
    },
    'vite:extendConfig'(config, { isClient }) {
      if (apiUrl && isClient && config.server && devServer) {
        config.server.middlewareMode = { server: devServer }
      }
    },
    ready(nuxt) {
      const server = nuxt.server
      if (apiUrl && nuxt.options.dev && server && 'upgrade' in server) {
        const upgrade = server.upgrade.bind(server)
        // Vite owns API upgrades; Nitro's devProxy only forwards HTTP requests.
        server.upgrade = (request: IncomingMessage, socket: Duplex, head: Buffer) => {
          if (!request.url?.startsWith('/api/')) {
            return upgrade(request, socket, head)
          }
        }
      }
    },
  },
  nitro: {
    prerender: {
      // The `/` route already writes `index.html`.
      ignore: ['/index.html'],
    },
    output: { publicDir: new URL('./exported', import.meta.url).pathname },
  },
  vite: {
    server: {
      allowedHosts: true,
      ...(apiUrl
        ? { proxy: { '/api/': { target: apiProxyTarget(apiUrl), changeOrigin: false, ws: true } } }
        : {}),
    },
  },
  telemetry: false,
  compatibilityDate: '2025-08-04',
  experimental: {
    checkOutdatedBuildInterval: false,
    defaults: { nuxtLink: { prefetchOn: { interaction: true, visibility: false } } },
  },
  typescript: { typeCheck: true },
})
