import { useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { BrowserOpenURL } from '../wailsjs/runtime/runtime'
import { backend, type CatalogState, type Drive, type Image, type Progress, type Source, type System, type Update } from './backend'
import { errText, fill, t } from './i18n'
import * as I from './icons'

// Windows draws its own title bar with the app's name and icon, so the page leaves out its own
const onWindows = navigator.userAgent.includes('Windows')
if (onWindows) document.documentElement.classList.add('windows')

type Screen = 'home' | 'writing' | 'done' | 'failed'
type Sheet = null | 'pick' | 'confirm' | 'stop' | 'more'
// what is chosen on the main screen: an image of a system from the list, or a local file
type Choice = { kind: 'image'; system: string; image: string } | { kind: 'local' } | null

/** At most six systems are tiles on the main screen (the ones the list marks featured); all are under More. */
const TILES = 6
const CATS = ['nas', 'desktop', 'server', 'virtualization', 'router', 'security', 'tools', 'windows']

// sizes in decimal units, as macOS shows them
// a drive this large is more likely an external disk with someone's data than a USB stick: it is never chosen on
// its own, is marked in the list, and needs a second yes before it is erased
const LARGE = 256e9
const isLarge = (d: Drive) => d.size > LARGE

function size(n: number) {
  if (n >= 10e9) return `${Math.round(n / 1e9)} GB`
  if (n >= 1e9) return `${(n / 1e9).toFixed(2)} GB`
  return `${Math.round(n / 1e6)} MB`
}
function rate(n: number) {
  return n > 0 ? `${Math.round(n / 1e6)} MB/s` : ''
}
function seconds(n: number) {
  if (!isFinite(n) || n <= 0) return ''
  const s = Math.ceil(n)
  return s >= 60 ? `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}` : `${s}s`
}
const opt = (im: Image, key: string) => im.options?.find((o) => o.key === key)?.value ?? ''
const busName = (d: Drive) => (d.bus === 'SD' ? t.sdCard : t.usbDrive)

export default function App() {
  const [cat, setCat] = useState<CatalogState>({ catalog: null, loading: true, error: '' })
  const [choice, setChoice] = useState<Choice>(null)
  const [local, setLocal] = useState<Source | null>(null)
  const [reading, setReading] = useState(false) // hashing a local file
  const [localErr, setLocalErr] = useState<string | null>(null)
  const [drives, setDrives] = useState<Drive[]>([])
  const [drive, setDrive] = useState<Drive | null>(null)
  const [pending, setPending] = useState<string | null>(null)
  const [largeOk, setLargeOk] = useState(false) // the second yes for a large drive
  const [sheet, setSheet] = useState<Sheet>(null)
  const [screen, setScreen] = useState<Screen>('home')
  const [update, setUpdate] = useState<Update | null>(null)
  const [failure, setFailure] = useState('failed')
  const [p, setP] = useState<Progress | null>(null)
  const [ejected, setEjected] = useState(true)
  const [written, setWritten] = useState('')
  const [asking, setAsking] = useState(false) // the image is ready; the password prompt is next

  // once per launch: say this copy started, and is there a newer Yuz Imager? Failures stay silent.
  useEffect(() => {
    backend.started(__APP_VERSION__, navigator.language).then(setUpdate, () => {})
  }, [])
  useEffect(() => backend.onProgress(setP), [])

  // The list never holds up the window: Go answers at once with what it knows (saved from the last start, or
  // nothing yet) and sends each answer from the release center as an event.
  useEffect(() => {
    const off = backend.onCatalog(setCat)
    backend.catalog().then(setCat, () => {})
    return off
  }, [])
  // Without a list (nothing published, or no network) only Local file is shown, with no error; the list is asked
  // for again quietly every 30 seconds, so the systems appear once it can be fetched.
  const failed = !cat.catalog && !cat.loading && !!cat.error
  useEffect(() => {
    if (!failed) return
    const id = setTimeout(() => backend.refresh(), 30000)
    return () => clearTimeout(id)
  }, [failed, cat])

  const systems = cat.catalog?.systems ?? []
  const system = choice?.kind === 'image' ? systems.find((s) => s.id === choice.system) : undefined
  const image = choice?.kind === 'image' ? system?.images.find((i) => i.id === choice.image) : undefined
  // a newer list may drop what was chosen
  useEffect(() => {
    if (choice?.kind === 'image' && cat.catalog && !image && !(choice.image === '' && system?.page)) setChoice(null) // a Windows choice waits for its languages
  }, [cat.catalog, choice, image])
  const chosenSize = image?.size ?? (choice?.kind === 'local' ? local?.size ?? 0 : 0)
  const chosenName = image?.title ?? (choice?.kind === 'local' ? local?.name ?? '' : '')

  // keep the drive list current while on the main screen; drives appear and vanish as they are plugged in
  useEffect(() => {
    if (screen !== 'home') return
    let live = true
    const poll = () =>
      backend.drives(chosenSize).then(
        (l) => {
          if (!live) return
          setDrives(l)
          // the drive shown stays while it is plugged in and big enough; a single drive is taken as the choice
          setDrive((d) => {
            if (d) return l.find((x) => x.id === d.id && !x.tooSmall) ?? null
            return l.length === 1 && !l[0].tooSmall && !isLarge(l[0]) ? l[0] : null
          })
        },
        () => live && setDrives([]),
      )
    poll()
    const id = setInterval(poll, 2000)
    return () => {
      live = false
      clearInterval(id)
    }
  }, [screen, chosenSize])

  const pickSystem = (s: System) => {
    if (!s.images?.length) {
      // Windows: Microsoft offers it only on its own site; the line below says so and links there
      if (s.page) setChoice({ kind: 'image', system: s.id, image: '' })
      return
    }
    if (choice?.kind === 'image' && choice.system === s.id) return
    setChoice({ kind: 'image', system: s.id, image: s.images[0].id })
  }
  const openLocal = async (get: () => Promise<Source | null>) => {
    setLocalErr(null)
    setReading(true)
    setP(null)
    try {
      const s = await get()
      if (s) setLocal(s)
    } catch (e) {
      if (String(e) !== 'cancelled') setLocalErr(String(e))
    } finally {
      setReading(false)
    }
  }
  const chooseFile = () => openLocal(() => backend.chooseFile(t.chooseTitle))
  // an image dropped on the main screen becomes the local file, as if chosen in the dialog
  const canDrop = screen === 'home' && !sheet && !reading
  const dropRef = useRef({ canDrop, openLocal })
  dropRef.current = { canDrop, openLocal }
  useEffect(() => backend.onDrop((path) => {
    if (!dropRef.current.canDrop) return
    setChoice({ kind: 'local' })
    dropRef.current.openLocal(() => backend.openFile(path))
  }), [])
  const pickLocal = () => {
    if (choice?.kind === 'local') return
    setChoice({ kind: 'local' })
    if (!local) chooseFile()
  }
  const openPicker = () => {
    setPending(drive?.id ?? drives.find((d) => !d.tooSmall && !isLarge(d))?.id ?? null)
    setSheet('pick')
  }

  const write = async () => {
    if (!drive || !chosenName) return
    const d = drive
    setSheet(null)
    setP(null)
    setWritten(chosenName)
    setAsking(false)
    setDrives([]) // listed again when back on the main screen
    setScreen('writing')
    try {
      if (image) await backend.prepare(image.id) // download, or check the copy downloaded before
      else await backend.useLocal()
      setP(null)
      setAsking(true)
      setEjected((await backend.write(d.id)).ejected)
      setScreen('done')
    } catch (e) {
      setFailure(String(e))
      setScreen('failed')
    }
    setSheet(null)
  }
  const finish = () => {
    setDrive(null)
    setScreen('home')
  }

  const ready = !!drive && !!chosenName && !reading && chosenSize <= drive.size

  let view: ReactNode
  if (screen === 'writing') view = <Writing p={p} drive={drive} name={written} asking={asking} onStop={() => setSheet('stop')} />
  else if (screen === 'done')
    view = (
      <Result ok title={t.doneTitle} sub={fill(ejected ? t.doneSub : t.doneSubEject, { name: written })}>
        <button className="pill" onClick={finish}>{t.done}</button>
      </Result>
    )
  else if (screen === 'failed')
    view = (
      <Result title={t.failTitle} sub={errText(failure)}>
        <button className="pill" onClick={finish}>{t.back}</button>
      </Result>
    )
  else
    view = (
      <Home
        cat={cat} systems={systems} choice={choice} image={image} system={system} local={local} reading={reading}
        localErr={localErr} p={p} drive={drive} drives={drives} ready={ready}
        onSystem={pickSystem} onImage={(id) => system && setChoice({ kind: 'image', system: system.id, image: id })}
        onLocal={pickLocal} onChooseFile={chooseFile} onCancelRead={() => backend.cancel()} onMore={() => setSheet('more')}
        onPick={openPicker} onWrite={() => { setLargeOk(false); setSheet('confirm') }}
      />
    )

  return (
    <div className={`win ${onWindows ? 'windows' : ''} ${canDrop ? 'droppable' : ''}`}>
      <div className="drop"><span className="dropbox">{I.file}<b>{t.dropTitle}</b><span>{t.dropSub}</span></span></div>
      <div className="tb">
        <div className="name">{I.logo}Yuz Imager</div>
      </div>
      <div className="view" key={screen === 'home' ? 'home' : screen}>{view}</div>
      {screen === 'home' && (
        <div className="ver">
          v{__APP_VERSION__}
          {update && (
            <a href={update.url} onClick={(e) => { e.preventDefault(); BrowserOpenURL(update.url) }}>
              {fill(t.newVersion, { v: update.version })}
            </a>
          )}
        </div>
      )}
      {sheet === 'more' && (
        <Browse systems={systems} chosen={system?.id} onPick={(s) => { setSheet(null); pickSystem(s) }} onClose={() => setSheet(null)} />
      )}
      {sheet === 'pick' && (
        <div className="scrim">
          <div className="sheet pick">
            <h3>{t.pickTitle}</h3>
            <p>{t.pickSub}</p>
            {drives.length === 0 ? (
              <div className="empty">
                <div className="tile0 pulse">{I.usbBig}</div>
                <div className="et">{t.plugIn}</div>
                <div className="es">{t.plugInSub}</div>
              </div>
            ) : (
              <div className="list">
                {drives.map((d) => {
                  const on = pending === d.id && !d.tooSmall
                  return (
                    <button key={d.id} className={`row ${on ? 'on' : ''}`} disabled={d.tooSmall} onClick={() => setPending(d.id)}>
                      <span className="ri">{d.bus === 'SD' ? I.sd : I.usbSmall}</span>
                      <span className="n"><b>{d.name}</b>{d.tooSmall ? <span>{t.tooSmall}</span> : isLarge(d) ? <span className="warn">{t.largeTag}</span> : <span>{busName(d)}</span>}</span>
                      <span className="sz">{size(d.size)}</span>
                      <span className="ck">{on ? I.check : null}</span>
                    </button>
                  )
                })}
              </div>
            )}
            <div className="btns foot">
              <button className="pill line" onClick={() => setSheet(null)}>{t.cancel}</button>
              <button
                className="pill"
                disabled={!drives.some((d) => d.id === pending && !d.tooSmall)}
                onClick={() => {
                  setDrive(drives.find((d) => d.id === pending) ?? null)
                  setSheet(null)
                }}
              >
                {t.select}
              </button>
            </div>
          </div>
        </div>
      )}
      {sheet === 'confirm' && drive && (
        <div className="scrim">
          <div className="sheet alert">
            <div className="ahead">
              <div className="warnmark">{I.warn}</div>
              <div>
                <h3>{t.eraseTitle}</h3>
                <p>{fill(t.eraseSub, { name: chosenName })}</p>
              </div>
            </div>
            <div className="drvrow">
              <span className="di">{drive.bus === 'SD' ? I.sd : I.usbMark}</span>
              <span><b>{drive.name}</b><span>{size(drive.size)} · {busName(drive)}</span></span>
            </div>
            {isLarge(drive) && (
              <label className="large">
                <span className="lw">{fill(t.largeWarn, { size: size(drive.size) })}</span>
                <span className="lc">
                  <input type="checkbox" checked={largeOk} onChange={(e) => setLargeOk(e.target.checked)} />
                  {fill(t.largeOk, { size: size(drive.size) })}
                </span>
              </label>
            )}
            <div className="hint">{(choice?.kind === 'local' && local?.windows)  ? t.winErase : t.passwordNext}</div>
            <div className="btns">
              <button className="pill line" autoFocus onClick={() => setSheet(null)}>{t.cancel}</button>
              <button className="pill red" disabled={isLarge(drive) && !largeOk} onClick={write}>{t.erase}</button>
            </div>
          </div>
        </div>
      )}
      {sheet === 'stop' && screen === 'writing' && (
        <div className="scrim">
          <div className="sheet alert">
            <div className="ahead">
              <div className="warnmark">{I.warn}</div>
              <div>
                <h3>{t.stopTitle}</h3>
                <p>{t.stopSub}</p>
              </div>
            </div>
            <div className="btns">
              <button className="pill line" autoFocus onClick={() => setSheet(null)}>{t.keep}</button>
              <button className="pill red" onClick={() => { backend.cancel(); setSheet(null) }}>{t.stop}</button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

// the tiles of the main screen: the systems marked featured, or else the first that can be written
function featured(systems: System[]) {
  const f = systems.filter((s) => s.featured && !s.soon)
  return (f.length ? f : systems.filter((s) => !s.soon)).slice(0, TILES)
}

// More: every system, by category, with a search box
function Browse({ systems, chosen, onPick, onClose }: { systems: System[]; chosen?: string; onPick(s: System): void; onClose(): void }) {
  const [cat, setCat] = useState('all')
  const [q, setQ] = useState('')
  const cats = ['all', ...CATS.filter((c) => systems.some((s) => s.category === c))]
  if (systems.some((s) => !CATS.includes(s.category))) cats.push('other')
  const inCat = (s: System) => cat === 'all' || s.category === cat || (cat === 'other' && !CATS.includes(s.category))
  const needle = q.trim().toLowerCase()
  const matches = (s: System) => s.name.toLowerCase().includes(needle) || (s.images ?? []).some((i) => i.title.toLowerCase().includes(needle))
  const shown = systems.filter((s) => (needle ? matches(s) : inCat(s)))
  useEffect(() => {
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', esc)
    return () => window.removeEventListener('keydown', esc)
  }, [onClose])
  return (
    <div className="scrim" onClick={onClose}>
      <div className="sheet browse" onClick={(e) => e.stopPropagation()}>
        <div className="bhead">
          <h3>{t.moreTitle}</h3>
          <label className="search">
            {I.search}
            <input autoFocus value={q} placeholder={t.search} onChange={(e) => setQ(e.target.value)} spellCheck={false} />
          </label>
          <button className="x" title={t.close} onClick={onClose}>{I.close}</button>
        </div>
        <div className="bbody">
          <nav className={needle ? 'dim' : ''}>
            {cats.map((c) => (
              <button key={c} className={!needle && cat === c ? 'on' : ''} onClick={() => { setCat(c); setQ('') }}>{t.cats[c] ?? c}</button>
            ))}
          </nav>
          <div className="bgrid">
            {shown.map((s) => (
              <button key={s.id} className={`bitem ${chosen === s.id ? 'on' : ''}`} disabled={s.soon} onClick={() => onPick(s)}>
                <Mark s={s} small />
                <span className="bn">{s.name}</span>
                {s.soon ? <span className="soon">{t.soon}</span> : chosen === s.id ? <span className="ck">{I.check}</span> : null}
              </button>
            ))}
            {!shown.length && <div className="none">{t.noMatch}</div>}
          </div>
        </div>
      </div>
    </div>
  )
}

// a system's mark: its logo in white on its brand color, or its initial when the list carries no logo
function Mark({ s, small }: { s: System; small?: boolean }) {
  const style = { '--c': s.color || '#636366' } as CSSProperties
  if (s.icon) {
    const url = `url("data:image/svg+xml;utf8,${encodeURIComponent(s.icon)}")`
    return (
      <span className={`mk brand ${small ? 'sm' : ''}`} style={style}>
        <i className="glyph" style={{ WebkitMaskImage: url, maskImage: url }} />
      </span>
    )
  }
  const word = s.name.split(/\s+/).find((w) => w.toLowerCase() !== 'linux') ?? s.name
  return (
    <span className={`mk brand mono ${small ? 'sm' : ''}`} style={style}>
      {word.charAt(0).toUpperCase()}
    </span>
  )
}

function Home(props: {
  cat: CatalogState; systems: System[]; choice: Choice; system?: System; image?: Image
  local: Source | null; reading: boolean; localErr: string | null; p: Progress | null
  drive: Drive | null; drives: Drive[]; ready: boolean
  onSystem(s: System): void; onImage(id: string): void; onLocal(): void; onChooseFile(): void; onCancelRead(): void
  onMore(): void; onPick(): void; onWrite(): void
}) {
  const { cat, systems, choice, system, image, drive } = props
  const tiles = featured(systems)
  const moreChosen = system && !tiles.some((s) => s.id === system.id) ? system : undefined
  const waiting = !cat.catalog && cat.loading

  return (
    <div className="home">
      <div className="grid">
        {waiting && Array.from({ length: TILES }, (_, i) => (
          <div key={i} className="tile wait"><span className="shim mk" /><span className="shim small" style={{ width: 64 }} /></div>
        ))}
        {tiles.map((s) => (
          <button key={s.id} className={`tile ${system?.id === s.id ? 'on' : ''}`} onClick={() => props.onSystem(s)}
            style={{ '--c': s.color || '#636366' } as CSSProperties}>
            <Mark s={s} />
            <span className="tn">{s.name}</span>
          </button>
        ))}
        {(systems.length > tiles.length || waiting) && (
          <button className={`tile ${moreChosen ? 'on' : ''}`} disabled={!systems.length} onClick={props.onMore}
            style={moreChosen ? { '--c': moreChosen.color || '#636366' } as CSSProperties : undefined}>
            {moreChosen ? <Mark s={moreChosen} /> : <span className="mk icon">{I.more}</span>}
            <span className="tn">{moreChosen ? moreChosen.name : t.more}</span>
          </button>
        )}
        <button className={`tile local ${choice?.kind === 'local' ? 'on' : ''}`} onClick={props.onLocal}
          style={{ '--c': 'var(--accent)' } as CSSProperties}>
          <span className="lic">{I.folderPlus}</span>
          <span className="lt"><b>{t.openImage}</b><span>{t.openImageSub}</span></span>
        </button>
      </div>

      <div className="subline">
        {choice?.kind === 'local' ? (
          <LocalLine {...props} />
        ) : system && image ? (
          <Options system={system} image={image} onImage={props.onImage} />
        ) : system?.page ? (
          <span>
            <span className="dim">{fill(t.winHint, { name: system.name })}</span>
            <button className="link" onClick={() => BrowserOpenURL(system.page!)}>{t.winGet}</button>
          </span>
        ) : (
          <span className="dim">{systems.length ? (cat.catalog?.offline ? t.offlineList : t.pickSystem) : waiting ? '\u00a0' : t.localSub}</span>
        )}
      </div>

      <div className="divider" />

      <div className="bar">
        <button className="drivecard" onClick={props.onPick}>
          <span className="dtile">{drive?.bus === 'SD' ? I.sd : I.usbMark}</span>
          <span className="dn">
            {drive ? <><b>{drive.name}</b><span>{size(drive.size)} · {busName(drive)}</span></>
              : props.drives.length ? <><b>{t.selectDrive}</b><span>{t.pickSub}</span></>
              : <><b className="dim">{t.noDrive}</b><span>{t.noDriveSub}</span></>}
          </span>
          <span className="chev">{I.chevron}</span>
        </button>
        <button className="go" disabled={!props.ready} onClick={props.onWrite}>
          {t.write}{I.arrow}
        </button>
      </div>
    </div>
  )
}

// the chosen image: a menu for each option that has more than one value, plain text for the rest, then its size
function Options({ system, image, onImage }: { system: System; image: Image; onImage(id: string): void }) {
  const keys = useMemo(() => {
    const ks: string[] = []
    for (const im of system.images) for (const o of im.options ?? []) if (!ks.includes(o.key)) ks.push(o.key)
    return ks
  }, [system])
  if (!keys.length) {
    return <span>{image.title}<span className="sep">•</span><span className="dim">{size(image.size)}</span></span>
  }
  // changing one option keeps the others when an image has them all, else takes the first image with the new value
  const change = (key: string, value: string) => {
    const want = (im: Image) => keys.every((k) => (k === key ? opt(im, k) === value : opt(im, k) === opt(image, k)))
    const next = system.images.find(want) ?? system.images.find((im) => opt(im, key) === value)
    if (next) onImage(next.id)
  }
  return (
    <span className="opts">
      <span>{system.name}</span>
      {keys.map((k) => {
        const values = [...new Set(system.images.map((im) => opt(im, k)).filter(Boolean))]
        const cur = opt(image, k)
        if (!cur) return null
        return (
          <span key={k} className="o">
            <span className="sep">•</span>
            {values.length > 1 ? (
              <label className="sel" title={t.opt[k] ?? k}>
                {cur}{I.chevron}
                <select value={cur} onChange={(e) => change(k, e.target.value)}>
                  {values.map((v) => <option key={v} value={v}>{v}</option>)}
                </select>
              </label>
            ) : cur}
          </span>
        )
      })}
      <span className="sep">•</span><span className="dim">{size(image.size)}</span>
    </span>
  )
}

function LocalLine(props: {
  local: Source | null; reading: boolean; localErr: string | null; p: Progress | null; onChooseFile(): void; onCancelRead(): void
}) {
  const { local, reading, p } = props
  if (reading) {
    const frac = p && p.total > 0 ? p.done / p.total : 0
    return (
      <span>
        {t.reading} {Math.floor(frac * 100)}%
        <button className="link" onClick={props.onCancelRead}>{t.cancel}</button>
      </span>
    )
  }
  const again = <button className="link" onClick={props.onChooseFile}>{t.chooseTitle}</button>
  if (props.localErr) return <span><span className="bad">{errText(props.localErr)}</span>{again}</span>
  if (!local) return <span><span className="dim">{t.localSub}</span>{again}</span>
  return (
    <span className="opts">
      <span className="fname" title={local.name}>{local.name}</span>
      {local.windows && <span className="tag">{t.winTag}</span>}
      <span className="sep">•</span><span className="dim">{size(local.size)}</span>
      {again}
    </span>
  )
}

function Writing({ p, drive, name, asking, onStop }: { p: Progress | null; drive: Drive | null; name: string; asking: boolean; onStop(): void }) {
  const phase = p?.phase
  const frac = p && p.total > 0 && phase !== 'eject' ? p.done / p.total : phase === 'eject' ? 1 : 0
  const names: Record<string, string> = {
    download: t.downloading, check: t.checking, unpack: t.unpacking, hash: t.checking, write: t.writing, verify: t.verifying, eject: t.ejecting,
    format: t.formatting, copy: t.copying,
  }
  const status = names[phase ?? ''] ?? (asking ? t.preparing : t.starting)
  const left = p && p.rate > 0 && phase !== 'eject' ? seconds((p.total - p.done) / p.rate) : ''
  return (
    <>
      {/* each phase (write, then verify, …) starts a fresh number and bar instead of running the last one back to 0 */}
      <div className="huge fresh" key={`n-${phase}`}>{Math.floor(frac * 100)}<small>%</small></div>
      <div className={`track ${phase ? '' : 'wait'}`} key={`b-${phase}`}><i style={{ width: `${frac * 100}%` }} /></div>
      <div className="status">{status} · {name}</div>
      <div className="meta">
        {p && phase !== 'eject'
          ? [`${size(p.done)} / ${size(p.total)}`, rate(p.rate), left && fill(t.left, { s: left })].filter(Boolean).join(' · ')
          : drive?.name ?? ' '}
      </div>
      {phase !== 'eject' && (
        <div className="bottom"><button className="txt" onClick={onStop}>{t.stop}</button></div>
      )}
    </>
  )
}

function Result({ ok, title, sub, children }: { ok?: boolean; title: string; sub: string; children: ReactNode }) {
  return (
    <>
      <div className={`mark ${ok ? 'ok' : 'bad'}`}>{ok ? I.okBig : I.xBig}</div>
      <div className="title">{title}</div>
      <div className="sub">{sub}</div>
      <div className="rbtns">{children}</div>
    </>
  )
}
