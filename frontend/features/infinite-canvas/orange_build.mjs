import { build, loadConfigFromFile } from 'vite'
export async function bundle(outDir) {
  const { config } = await loadConfigFromFile(
    { command: 'build', mode: 'production' },
    './vite.config.ts'
  )
  return await build({
    ...config,
    configFile: false,
    base: '/orange-canvas/',
    publicDir: false,
    build: {
      outDir,
      emptyOutDir: false,
      cssCodeSplit: false,
      minify: 'esbuild',
      rollupOptions: {
        input: 'orange_entry.ts',
        preserveEntrySignatures: 'strict',
        output: {
          entryFileNames: 'workbench.js',
          assetFileNames: '[name][extname]',
          chunkFileNames: '[name]-[hash].js'
        }
      }
    }
  })
}
