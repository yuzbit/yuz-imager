import { readFileSync } from 'node:fs'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The app version has one home: info.productVersion in wails.json (it also goes into Info.plist)
const wails = JSON.parse(readFileSync(new URL('../wails.json', import.meta.url), 'utf8'))

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react()],
  define: { __APP_VERSION__: JSON.stringify(wails.info.productVersion) },
})
