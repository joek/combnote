// Prints the licences of the third-party software in the web app: its dependencies, and
// the parts of the build tools that end up in it.
import console from 'node:console'
import { readdirSync, readFileSync } from 'node:fs'
import { URL } from 'node:url'

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8')
const { packages } = JSON.parse(read('package-lock.json'))
const bundledTools = /^node_modules\/(workbox-(core|precaching|routing|strategies|window)|vite-plugin-pwa)$/
const onlyTypes = /\/(@types\/.*|typescript)$/

for (const path of Object.keys(packages).sort()) {
  if (!path || onlyTypes.test(path) || (packages[path].dev && !bundledTools.test(path))) continue
  const files = readdirSync(new URL(path, import.meta.url)).filter((name) => /^(licen[cs]e|copying|notice)/i.test(name))
  if (files.length === 0) throw new Error(`no licence found in ${path}`)
  const name = path.slice(path.lastIndexOf('node_modules/') + 'node_modules/'.length)
  console.log(`\n${'='.repeat(80)}\n${name} ${packages[path].version}`)
  for (const file of files) console.log(`\n${read(`${path}/${file}`).trim()}`)
}
