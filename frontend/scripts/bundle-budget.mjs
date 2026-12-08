// Fails when the built JS grows past its budget (.claude/docs/PLAN.md M21). The
// initial bundle is what the first screen loads: the entry, the shell it
// imports right away (App.svelte) and their static imports. App windows
// load later, on first use, and count only toward the total. A run loads one
// language (ADR 0010), so the total counts the largest language with its
// fallback dependencies.
import { readFileSync } from 'node:fs'
import process from 'node:process'
import { gzipSync } from 'node:zlib'

const BUDGET = {
  // Includes keeping the selected menu item visible during keyboard navigation.
  initialKB: 121.9, // gzip; 96 when set; lowered from 131 to 116 when the demo data and the generated Go models left the first screen (#384); the performance presets (#176) are read at start, before the first paint (~1.8); the lock screen shows the user's picture and name (~1); Check again recommends a preset and the wallpaper takes any color (~0.9); Terminal's solid background and scrollback live in the settings store, read at start (~0.1); M53 widget frame: the layout and store the desktop icons read to keep clear of widgets, and the chunk split from loading the layer and each widget on first use (~3.2); the Widgets app: its drawn icon, its entry and its words (~1.4); the Docker health widget: its entry and its words (~0.8); the Services widget: its entry and its words (~0.5); server tags: the chip, the picker's filter and the title bar's tag, which the shell shows at start (~1.2); the server menu in folders and its ⌘1…⌘9 order, which the shell reads at start (~0.3); the system logo beside a server's name, whose small component and loader the shell draws at start (~0.7); the launch setting: its first-launch choice and words, read at start (~0.2); the window drag setting joins the launch setting in the store the shell reads at start (~0.3); the wallpaper picture: its knob, its store and the choice of the picture, read at start (~0.8); the GPU process binding the shell's API module loads at start, and the preview's demo GPU (~0.4); reordering the Dock by dragging: its press, drag and easing code and the slot maths, which the shell draws at start (~1.1); connecting through a ProxyCommand: its field, the confirmation dialog the shell mounts, and the words in five languages (~1.2); M62: the shortcut column of right-click menus and the tag filter Spotlight's saved commands go through (~0.2); short names of saved commands: the two Terminal settings and the Settings link in the stores the shell reads at start (~0.2); the Auto check asking the app for the Linux GPU policy (#360): one more binding in the shared chunk, which renames the minified imports of nearly every chunk (~0.5); M63 local terminal: its binding in the API layer the shell loads at start (~0.4); the RAM widget: its entry, its words and the short size format (~0.3); changeable keyboard shortcuts (#421): the command list with every command's default keys, the key strings, keybindings.json's reading and checks, and the one key handler that the shell runs from the first key press (~6.3); the help dialog loads the first time it opens, not at start (-0.7); what export and import of the setup file (#425) added at start (~0.2); load mascots in the menu bar: their moods, the reading order and the choice of a mascot for each reading in the stores and the bar that the shell draws at start (~1.4), raised by the maintainer
  totalKB: 825.0, // gzip; 506 when set, 580 by v1.2; v1.3 added windows loaded on first use; the Docker cards' tech and framework logos (~28) load with Docker; M47 server search in Files and Logs (~4); M49 run on several servers (~6), with room for M48 Ansible import (~2); performance presets (~4); M51 SQLite rows with sort and filter, loaded with Database (~4); Settings as System Settings panes with search and drawn icons, loaded with Settings (~3); Git account page and one-click clone, Settings account and About panes (~3); wallpaper picker, preset recommendation and the account header's inline edits (~1); M54 Terminal color schemes with their tiles in Settings (~1.5); Terminal font and cursor, Editor font size, wrapping, line numbers, whitespace marks and indent (~2.2); M53 widget frame, its layer and the Monitor widget (~4.9); the Widgets app and its gallery (~3); the Docker health widget and its shared reading (~3); the widgets as dark cards with rings, grids of dots and area charts (~2); the Services widget and its bar (~3); the Disk widget (~2.5); server tags with their words in four languages (~1.5); server groups: All servers on the Finder layout with folders, loaded with that app (~1.6); the password switch in Security with its words and the key-checked change (~2.6); the 16 system logos of the server lists, a chunk loaded when the first server with a known system is drawn (~11.4); the window drag setting with the launch setting (~0.2); the wallpaper picture with its row in Settings and its words in four languages (~1.7); the list of files a cleanup would remove, with its words in four languages (~1.8); German, now the largest language and the one the total counts (~2.4); the GPU process table in Monitor → GPU, its sort and its words in four languages (~2); each language ordering its own dates: the words in the largest language (~0.2); the Korean interface: its name in the language lists and its loader; ko.ts is not the largest language, so the limit stays (~0.1); the French interface: its name in the language lists and its loader, with fr.ts now the largest language the total counts (~0.2); Open with sudo: its menu entry, confirmation and words in seven languages, which together with the 1Password naming fix (#336) took main just past 762 (~0.3); Arabic with its English fallback while the catalog is being translated; M62 saved commands in the Terminal: the picker loaded on first use, tags, {{placeholders}} and their words in eight languages (~5.3); short names typed in Terminal with Tab, their field, check and settings, words in eight languages (~2.5); zypper in Packages: its name in the read-only command lists of eight languages (~0.1); the Auto check asking the app for the Linux GPU policy (#360): one more binding in the shared chunk, which renames the minified imports of nearly every chunk (~2.9); M63 local terminal tabs: the + menu, the tab on this computer and its words in eight languages (~3.3); nginx in a Docker container (#370): the panel, the image rule it now shares with Docker in a chunk of its own and its words in eight languages (~0.8); the RAM widget, its split, its short sizes and its words (~2.9); Files: the right-click menu of sidebar and path bar folders and its help line in eight languages (~0.1); the Viewer app for pictures from Files (#356, its own chunk, loaded when a picture opens) and Podman in the Docker app (#289), raised by the maintainer (~2.7); the Ollama app (#387): its window, models table and playground loaded on first use, its words in the largest language, its mark in a chunk of its own that the first tile showing it loads (~2.1), and its entry, bindings and events in the first screen (~0.6) (~15.2); Connect all in All servers (#282): the run, its bar and its words, loaded with that app, raised by the maintainer (~1.1); Tabby and Voltius import (#355): the two tabs of the import dialog, the list of hosts with their notes and skip reasons, loaded with that dialog, its API functions and bindings, and their words in eight languages (~3.8), with the Option/Shift-drag help line from #417, raised by the maintainer (~0.1); the powerline separators drawn to fill the row without GPU (#413): their shapes and the hook into xterm's DOM rows, loaded with Terminal, raised by the maintainer (~0.6); nginx in a Docker container, step 2 (#370): the container list, its sites, test and reload, and the read-only file view, loaded with Nginx, raised by the maintainer (~2.3); export and import of the encrypted setup file (ADR 0041): its dialog loaded on first use, API functions, bindings and words in eight languages, raised by the maintainer (~3.6); changeable keyboard shortcuts (#421): Settings → Keyboard with its recorder, loaded with Settings, the command names and the pane's words in the largest language, and the first-screen part (~11.6); the help dialog in a chunk of its own, loaded the first time it opens (~0.9); Export and Import setup as commands (~0.1); MP4 video in the Viewer (#356): playback, its range requests and its words in eight languages, loaded with the Viewer, raised by the maintainer (~1.1); one List as root confirmation for a folder and what is inside it (#434): the rules in rootTrees.ts and their wiring, loaded with Files, raised by the maintainer (~0.3); load mascots in the menu bar: the mood and the component with its moves, the choice in Settings and its words in eight languages (~1.7), raised by the maintainer; a mascot chosen for each reading, with its row in Settings and its words (~0.3), raised by the maintainer; the menu bar list in Settings with its drag handles to reorder the readings, and a mascot for disk I/O (~0.5), raised by the maintainer; merging main into the mascots branch (~0.2, measured 824.919), raised by the maintainer
}

const dist = new URL('../dist/', import.meta.url)
const manifest = JSON.parse(readFileSync(new URL('.vite/manifest.json', dist), 'utf8'))

const gz = (file) => gzipSync(readFileSync(new URL(file, dist))).length / 1024

function walk(key, files) {
  const chunk = manifest[key]
  if (!chunk || files.has(chunk.file)) return
  files.add(chunk.file)
  for (const k of chunk.imports ?? []) walk(k, files)
}

const initial = new Set()
walk('index.html', initial)
walk('src/App.svelte', initial)

const sum = (files) => [...files].filter((f) => f.endsWith('.js')).reduce((s, f) => s + gz(f), 0)
const isLocale = (key) => /^src\/lib\/i18n\/[a-z]+\.ts$/.test(key) && !key.endsWith('index.ts')
const locales = Object.keys(manifest).filter(isLocale)
const app = new Set()
for (const [key, chunk] of Object.entries(manifest)) {
  if ((chunk.isEntry || chunk.isDynamicEntry) && !isLocale(key)) walk(key, app)
}

const languageSizes = locales.map((key) => {
  const files = new Set()
  walk(key, files)
  return sum([...files].filter((file) => !app.has(file)))
})
const initialKB = sum(initial)
const totalKB = sum(app) + Math.max(0, ...languageSizes)

console.log(`initial JS: ${initialKB.toFixed(1)} kB gzip (budget ${BUDGET.initialKB})`)
console.log(`total JS:   ${totalKB.toFixed(1)} kB gzip (budget ${BUDGET.totalKB})`)
if (initialKB > BUDGET.initialKB || totalKB > BUDGET.totalKB) {
  console.error('JS bundle over budget')
  process.exit(1)
}
