import { fileURLToPath } from 'node:url'
import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import { uiText } from './src/resources/uiText.js'

const htmlText = {
  APP_NAME: uiText.common.appName,
  OFFLINE_TITLE: uiText.offline.title,
  OFFLINE_HEADING: uiText.offline.heading,
  OFFLINE_DESCRIPTION: uiText.offline.description,
  REFRESH_LABEL: uiText.common.refresh,
}

const htmlTextResources = {
  name: 'html-text-resources',
  transformIndexHtml(html) {
    return html.replace(/%([A-Z_]+)%/g, (placeholder, key) => {
      if (!Object.hasOwn(htmlText, key)) return placeholder
      return htmlText[key].replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')
    })
  },
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const backendTarget = env.VITE_API_TARGET || 'http://localhost'

  return {
    plugins: [vue(), htmlTextResources],
    build: {
      rolldownOptions: {
        input: {
          main: fileURLToPath(new URL('./index.html', import.meta.url)),
          offline: fileURLToPath(new URL('./offline.html', import.meta.url)),
        },
      },
    },
    test: {
      environment: 'jsdom',
      include: ['src/**/*.{test,spec}.{js,ts}'],
    },
    server: {
      proxy: {
        '/api': {
          target: backendTarget,
          changeOrigin: true,
        },
      },
    },
  }
})
