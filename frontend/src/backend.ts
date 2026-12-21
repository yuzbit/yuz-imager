// The Go side, as bound by Wails. When the page runs in a plain browser during development (npm run dev),
// a simulated backend stands in so the screens can be tried without the app.
import * as Go from '../wailsjs/go/main/App'
import { EventsOn, OnFileDrop, OnFileDropOff } from '../wailsjs/runtime/runtime'

export interface Option { key: string; value: string }
export interface Image { id: string; title: string; options: Option[] | null; size: number }
export interface System {
  id: string; name: string; color: string; icon: string
  category: string; featured: boolean; soon: boolean; page?: string; images: Image[]
}
export interface Catalog { systems: System[]; offline: boolean }
/** What is known about the list of systems: the list so far, whether it is being fetched, why the last fetch failed. */
export interface CatalogState { catalog: Catalog | null; loading: boolean; error: string }
export interface Source { name: string; size: number; windows?: boolean }
export interface Drive { id: string; name: string; size: number; bus: string; tooSmall: boolean }
export interface Update { version: string; url: string }
export interface Written { seconds: number; ejected: boolean }
export interface Progress { phase: 'check' | 'download' | 'unpack' | 'hash' | 'write' | 'verify' | 'eject'; done: number; total: number; rate: number }

export interface Backend {
  catalog(): Promise<CatalogState>
  refresh(): Promise<void>
  onCatalog(f: (s: CatalogState) => void): () => void
  prepare(imageId: string): Promise<Source>
  chooseFile(title: string): Promise<Source | null>
  openFile(path: string): Promise<Source | null>
  onDrop(f: (path: string) => void): () => void
  useLocal(): Promise<void>
  clearSource(): Promise<void>
  drives(size: number): Promise<Drive[]>
  write(driveId: string): Promise<Written>
  cancel(): Promise<void>
  started(version: string, lang: string): Promise<Update | null>
  onProgress(f: (p: Progress) => void): () => void
}

const real: Backend = {
  catalog: () => Go.Catalog() as Promise<CatalogState>,
  refresh: () => Go.Refresh(),
  onCatalog: (f) => EventsOn('catalog', f),
  prepare: (id) => Go.Prepare(id) as Promise<Source>,
  chooseFile: (title) => Go.ChooseFile(title) as Promise<Source | null>,
  openFile: (path) => Go.OpenFile(path) as Promise<Source | null>,
  onDrop: (f) => {
    OnFileDrop((_x, _y, paths) => { if (paths?.length) f(paths[0]) }, true)
    return () => OnFileDropOff()
  },
  useLocal: () => Go.UseLocal(),
  clearSource: () => Go.ClearSource(),
  drives: (size) => Go.Drives(size).then((d) => (d ?? []) as Drive[]),
  write: (id) => Go.Write(id) as Promise<Written>,
  cancel: () => Go.Cancel(),
  started: (v, lang) => Go.Started(v, lang).then((u) => (u ?? null) as Update | null),
  onProgress: (f) => EventsOn('progress', f),
}

// ?slow shows the loading state for 3 s, ?offline a failed first fetch
function simulated(): Backend {
  const GB = 1e9
  const sample: Catalog = {
    offline: false,
    systems: [
      { id: 'yesnas', name: 'YesNAS', color: '#0A84FF', icon: '', category: 'nas', featured: true, soon: false, images: [{ id: 'yesnas', title: 'YesNAS 0.7.1', options: null, size: 1.01 * GB }] },
      { id: 'ubuntu', name: 'Ubuntu', color: '#E95420', icon: '', category: 'desktop', featured: true, soon: false, images: [
        { id: 'u26d', title: 'Ubuntu Desktop 26.04.1 LTS', options: [{ key: 'version', value: '26.04.1 LTS' }, { key: 'edition', value: 'Desktop' }], size: 6.48 * GB },
        { id: 'u26s', title: 'Ubuntu Server 26.04.1 LTS', options: [{ key: 'version', value: '26.04.1 LTS' }, { key: 'edition', value: 'Server' }], size: 3.2 * GB },
        { id: 'u24d', title: 'Ubuntu Desktop 24.04.5 LTS', options: [{ key: 'version', value: '24.04.5 LTS' }, { key: 'edition', value: 'Desktop' }], size: 6.1 * GB },
      ] },
      { id: 'debian', name: 'Debian', color: '#D70A53', icon: '', category: 'desktop', featured: true, soon: false, images: [
        { id: 'dg', title: 'Debian 13.8.0 GNOME', options: [{ key: 'edition', value: 'GNOME' }], size: 3.4 * GB },
        { id: 'dn', title: 'Debian 13.8.0 network installer', options: [{ key: 'edition', value: 'Network installer' }], size: 0.75 * GB },
      ] },
      { id: 'fedora', name: 'Fedora', color: '#51A2DA', icon: '', category: 'desktop', featured: true, soon: false, images: [{ id: 'f', title: 'Fedora Workstation 45', options: [{ key: 'edition', value: 'Workstation' }], size: 2.6 * GB }] },
      { id: 'mint', name: 'Linux Mint', color: '#87CF3E', icon: '', category: 'desktop', featured: true, soon: false, images: [{ id: 'm', title: 'Linux Mint 27 Cinnamon', options: [{ key: 'edition', value: 'Cinnamon' }], size: 3 * GB }] },
      { id: 'arch', name: 'Arch Linux', color: '#1793D1', icon: '', category: 'desktop', featured: true, soon: false, images: [{ id: 'a', title: 'Arch Linux 2026.12.01', options: null, size: 1.4 * GB }] },
      { id: 'proxmox', name: 'Proxmox VE', color: '#E57000', icon: '', category: 'virtualization', featured: false, soon: false, images: [{ id: 'k', title: 'Kali Linux 2026.3 Installer', options: null, size: 4.4 * GB }] },
      { id: 'windows', name: 'Windows 11', color: '#0078D4', icon: '', category: 'windows', featured: false, soon: false, page: 'https://www.microsoft.com/software-download/windows11', images: [] },
      { id: 'openwrt', name: 'OpenWrt', color: '#00B5E2', icon: '', category: 'router', featured: false, soon: false, images: [{ id: 'al', title: 'Alpine 3.25.1 Standard', options: null, size: 0.4 * GB }] },
    ],
  }
  let listeners: ((p: Progress) => void)[] = []
  let onCat: ((s: CatalogState) => void) | null = null
  let tries = 0
  let stop = false
  let cur = 0
  const answer = () => onCat?.(location.search.includes('offline') && tries++ < 1
    ? { catalog: null, loading: false, error: 'offline' }
    : { catalog: sample, loading: false, error: '' })
  const emit = (p: Progress) => listeners.forEach((f) => f(p))
  const run = (phase: Progress['phase'], total: number, rate: number) =>
    new Promise<void>((ok, fail) => {
      let done = 0
      const id = setInterval(() => {
        if (stop) { clearInterval(id); stop = false; fail('cancelled'); return }
        done = Math.min(total, done + rate / 10)
        emit({ phase, done, total, rate })
        if (done >= total) { clearInterval(id); ok() }
      }, 100)
    })
  return {
    catalog: async () => ({ catalog: null, loading: true, error: '' }),
    refresh: async () => { setTimeout(answer, 1500) },
    onCatalog: (f) => { onCat = f; setTimeout(answer, location.search.includes('slow') ? 3000 : 500); return () => { onCat = null } },
    prepare: async (id) => {
      const im = sample.systems.flatMap((s) => s.images).find((i) => i.id === id)!
      cur = im.size
      await run('download', im.size, 400e6)
      return { name: im.title, size: im.size }
    },
    chooseFile: async () => {
      cur = 2e9
      await run('hash', cur, 900e6)
      return { name: 'my-image.iso', size: cur }
    },
    openFile: async (path) => {
      cur = 2e9
      await run('hash', cur, 900e6)
      return { name: path.split('/').pop() || path, size: cur }
    },
    onDrop: () => () => {},
    useLocal: async () => { cur = 2e9 },
    clearSource: async () => {},
    drives: async (size) => [
      { id: 'disk7', name: 'SD Card', size: 512e6, bus: 'SD', tooSmall: size > 512e6 },
      { id: 'disk4', name: 'ProductCode', size: 63e9, bus: 'USB', tooSmall: size > 63e9 },
    ],
    write: async () => {
      await new Promise((r) => setTimeout(r, 800))
      await run('write', cur, 600e6)
      await run('verify', cur, 900e6)
      emit({ phase: 'eject', done: 0, total: 1, rate: 0 })
      await new Promise((r) => setTimeout(r, 500))
      return { seconds: 17, ejected: true }
    },
    cancel: async () => { stop = true },
    started: async () => null,
    onProgress: (f) => {
      listeners.push(f)
      return () => { listeners = listeners.filter((x) => x !== f) }
    },
  }
}

const inApp = typeof window !== 'undefined' && 'go' in window
export const backend: Backend = inApp || !import.meta.env.DEV ? real : simulated()
