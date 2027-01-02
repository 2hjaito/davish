import { svelte } from '@sveltejs/vite-plugin-svelte'
import { readFileSync } from 'node:fs'
import type { Plugin } from 'vite'
import { defineConfig } from 'vitest/config'

// The version shown in About comes from wails.json, the one the build stamps.
const wails = JSON.parse(readFileSync(new URL('../wails.json', import.meta.url), 'utf8')) as {
  info: { productVersion: string }
}

const mainScript = '<script src="./src/main.ts" type="module"></script>'
const viewport = 'content="width=device-width, initial-scale=1.0"'

/**
 * The phone app's build (vite build --mode mobile, ADR 0050) runs the Go
 * core through Capacitor instead of Wails: its page loads
 * lib/api/mobile/install.ts before main.ts. The desktop build never
 * includes it.
 */
function mobileEntry(): Plugin {
  return {
    name: 'davish-mobile-entry',
    transformIndexHtml: {
      // Before Vite bundles the page's scripts.
      order: 'pre',
      handler(html) {
        if (!html.includes(mainScript)) throw new Error('index.html: main.ts script tag not found')
        if (!html.includes(viewport)) throw new Error('index.html: viewport meta not found')
        // The page runs under the phone's system bars (Capacitor's SystemBars).
        // It is an app, not a page: no pinch zoom, and no zoom iOS does on
        // its own when a field with text under 16px takes the focus, which
        // stayed on and cut the screen off. Text size is in Settings.
        html = html.replace(
          viewport,
          `${viewport.slice(0, -1)}, maximum-scale=1, user-scalable=no, viewport-fit=cover"`,
        )
        return html.replace(
          mainScript,
          `<script src="./src/lib/api/mobile/install.ts" type="module"></script>\n    ${mainScript}`,
        )
      },
    },
  }
}

/**
 * The build davish-web serves to a browser (vite build --mode web, ADR 0061):
 * lib/api/web/install.ts puts HTTP calls in the place of the Wails runtime.
 */
function webEntry(): Plugin {
  return {
    name: 'davish-web-entry',
    transformIndexHtml: {
      order: 'pre',
      handler(html) {
        if (!html.includes(mainScript)) throw new Error('index.html: main.ts script tag not found')
        return html.replace(
          mainScript,
          `<script src="./src/lib/api/web/install.ts" type="module"></script>\n    ${mainScript}`,
        )
      },
    },
  }
}

/** The modes whose bridge replaces Wails, with the folder each is built to. */
const BRIDGED: Record<string, { plugin: () => Plugin; outDir: string }> = {
  mobile: { plugin: mobileEntry, outDir: 'dist-mobile' },
  web: { plugin: webEntry, outDir: 'dist-web' },
}

export default defineConfig(({ mode }) => ({
  plugins: BRIDGED[mode] ? [svelte(), BRIDGED[mode].plugin()] : [svelte()],
  // The manifest lets scripts/bundle-budget.mjs tell the first screen's
  // chunks from those loaded later. The phone app's build goes elsewhere,
  // so the budget measures only the desktop.
  build: {
    manifest: true,
    outDir: BRIDGED[mode]?.outDir ?? 'dist',
    // The bridge must run before any module that reads hasRuntime. Merged
    // into the entry it would run after the entry's static imports, so it
    // gets a chunk of its own, the entry's first import.
    rolldownOptions: BRIDGED[mode]
      ? {
          output: {
            codeSplitting: {
              groups: [{ name: `${mode}-bridge`, test: /lib\/api\/(mobile|web)\// }],
            },
          },
        }
      : undefined,
  },
  define: {
    __APP_VERSION__: JSON.stringify(wails.info.productVersion),
    // Off in a build an app store updates (DAVISH_STORE=fdroid).
    __SELF_UPDATE__: JSON.stringify(!process.env.DAVISH_STORE),
  },
  // Lets *.svelte.test.ts load Svelte's client build (see below); the
  // other tests keep the server one.
  resolve: process.env.VITEST ? { conditions: ['browser'] } : undefined,
  test: {
    setupFiles: ['src/test-setup.ts'],
    projects: [
      {
        extends: true,
        test: {
          name: 'unit',
          include: ['src/**/*.test.ts'],
          exclude: ['src/**/*.svelte.test.ts'],
        },
      },
      // Tests of effects: under the default environment Svelte loads its
      // server build, where effects never run.
      {
        extends: true,
        test: {
          name: 'runes',
          include: ['src/**/*.svelte.test.ts'],
          environment: './src/test-env-client.ts',
        },
      },
    ],
  },
}))
