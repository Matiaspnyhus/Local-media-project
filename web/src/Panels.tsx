import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { api, type ApiError, type Diagnostics, type Prefs, type Settings, type UpdateStatus } from './api'
import { builtInChunks } from './caps'
import { Say, Sign } from './parts'

// Panel is a sheet that opens beside the library, or over all of it on a
// phone. It never holds the keyboard: Tab goes on into the library after its
// last control. Where the panel covers the library it then closes, so that
// the keyboard is never somewhere that cannot be seen.
function Panel({ title, children, onClose }: { title: string; children: ReactNode; onClose: (giveBack: boolean) => void }) {
  const heading = useRef<HTMLHeadingElement | null>(null)
  const sheet = useRef<HTMLElement | null>(null)
  const covers = () => !!sheet.current && sheet.current.offsetWidth > window.innerWidth * 0.9
  useEffect(() => {
    heading.current?.focus({ preventScroll: true })
    if (covers()) document.documentElement.classList.add('covered')
    return () => document.documentElement.classList.remove('covered')
  }, [])
  return (
    <aside
      className="panel"
      ref={sheet}
      aria-labelledby="panel-title"
      onKeyDown={(e) => e.key === 'Escape' && onClose(true)}
      onBlur={(e) => {
        const to = e.relatedTarget as Node | null
        if (to && !e.currentTarget.contains(to) && covers()) onClose(false)
      }}
    >
      <div className="panel-head">
        <h2 id="panel-title" ref={heading} tabIndex={-1}>
          {title}
        </h2>
        <button className="quiet" onClick={() => onClose(true)}>
          <Sign of="close" /> Close
        </button>
      </div>
      {children}
    </aside>
  )
}

export function SettingsPanel({ isOwner, onChanged, onClose }: { isOwner: boolean; onChanged: () => void; onClose: (giveBack: boolean) => void }) {
  return (
    <Panel title="Settings" onClose={onClose}>
      <PlaybackCard />
      {isOwner && <SettingsCard onChanged={onChanged} />}
      {isOwner && <UpdateCard />}
    </Panel>
  )
}

export function ConnectPanel({ urls, onClose }: { urls: string[]; onClose: (giveBack: boolean) => void }) {
  return (
    <Panel title="Open on another device" onClose={onClose}>
      <section className="part" data-testid="connect">
        {urls.length === 0 ? (
          <Say kind="warn">No home network address was found. Is this PC connected to your Wi-Fi or network?</Say>
        ) : (
          <ol className="ways">
            <li>Connect the phone, tablet or other PC to the same Wi-Fi.</li>
            <li>
              Type this address into its browser, or scan the code with its camera:
              {urls.map((u) => (
                <p className="addr" key={u}>
                  {u}
                </p>
              ))}
              <img className="qr" src="/api/connect/qr.png?i=0" alt="QR code for the address above" />
            </li>
            <li>Sign in with the same user name and password.</li>
          </ol>
        )}
        {urls.length > 0 && (
          <p className="dim small">
            On an iPhone, the Share button in Safari has "Add to Home Screen", which gives Local Media its own icon.
          </p>
        )}
      </section>
    </Panel>
  )
}

function SettingsCard({ onChanged }: { onChanged: () => void }) {
  const [st, setSt] = useState<Settings | null>(null)
  const [key, setKey] = useState('')
  const [msg, setMsg] = useState('')
  const [busy, setBusy] = useState(false)
  const load = useCallback(() => {
    api.settings().then(setSt).catch((e: ApiError) => setMsg(e.message))
  }, [])
  useEffect(load, [load])
  const working = !!st && st.tmdbKeySaved && st.online && (st.lookups.running || st.lookups.pending > 0) && !st.lookups.problem
  useEffect(() => {
    if (!working) return
    const t = window.setTimeout(() => {
      load()
      onChanged()
    }, 3000)
    return () => window.clearTimeout(t)
  }, [working, st, load, onChanged])

  const save = (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setMsg('')
    api
      .setTmdbKey(key)
      .then(() => {
        setKey('')
        setMsg('Key saved. Looking up your films and shows now.')
        load()
      })
      .catch((err: ApiError) => setMsg(err.message))
      .then(() => setBusy(false))
  }
  const toggle = (on: boolean) => api.setOnline(on).then(load, (e: ApiError) => setMsg(e.message))
  const remove = () => api.setTmdbKey('').then(load, (e: ApiError) => setMsg(e.message))

  return (
    <section className="part" data-testid="settings">
      <h3>Posters and descriptions from the internet</h3>
      <p className="dim">
        They come from TMDB, a free film and TV database. Only titles and years are sent, never file names or anything
        else about your PC. Your key stays on this PC.
      </p>
      {st && st.tmdbKeySaved ? (
        <>
          <p>
            A TMDB key is saved. {st.lookups.found} found, {st.lookups.notFound} not found
            {st.lookups.pending > 0 ? `, ${st.lookups.pending} still to look up` : ''}.
          </p>
          {st.lookups.problem && <Say kind="bad">Lookups stopped: {st.lookups.problem}.</Say>}
          <label className="check">
<input type="checkbox" checked={st.online} onChange={(e) => toggle(e.target.checked)} />
<span>Look up new films
              and shows online</span>
</label>
          <button onClick={remove}>Remove the key</button>
        </>
      ) : (
        <form onSubmit={save}>
          <label htmlFor="tmdbkey">TMDB API key (the short one, 32 letters and digits)</label>
          <input id="tmdbkey" type="password" autoComplete="off" value={key} onChange={(e) => setKey(e.target.value)} />
          <p>
            <button className="primary" type="submit" disabled={busy || !key.trim()}>
              {busy ? 'Checking the key…' : 'Save key'}
            </button>
          </p>
        </form>
      )}
      {msg && <Say kind="info" role="status">{msg}</Say>}
    </section>
  )
}

function UpdateCard() {
  const [st, setSt] = useState<UpdateStatus | null>(null)
  const [msg, setMsg] = useState('')
  const [waiting, setWaiting] = useState('') // the version we were on when a restart began
  const [interrupts, setInterrupts] = useState('') // whose film installing now can stop, as the server put it
  const load = useCallback(() => {
    api.update().then(setSt).catch(() => undefined)
  }, [])
  useEffect(load, [load])
  // While a new version waits for a quiet moment, keep what is shown about
  // it true: who is watching changes, and the wait ends with a restart.
  const held = !!st?.waiting && !waiting
  const heldOn = st?.current || ''
  useEffect(() => {
    if (!held) return
    const t = window.setInterval(() => {
      api
        .update()
        .then((now) => {
          if (now.current !== heldOn) window.location.reload()
          else setSt(now)
        })
        .catch(() => undefined)
    }, 20000)
    return () => window.clearInterval(t)
  }, [held, heldOn])
  // While the program restarts into another version, ask now and then
  // whether it is back, and reload the page when it is. It may also turn
  // out not to restart: the update failed and was undone; or the install
  // stopped short, because someone began to watch after the button was
  // pressed (it then waits for a quiet moment) or because the new version
  // could not be fetched. The card then shows how things stand.
  useEffect(() => {
    if (!waiting) return
    const t = window.setInterval(() => {
      api
        .update()
        .then((now) => {
          if (now.current !== waiting) window.location.reload()
          else if (now.lastResult === 'failed' || (!now.installing && (now.waiting || !!now.problem))) {
            setWaiting('')
            setSt(now)
            setMsg('')
          }
        })
        .catch(() => undefined)
    }, 1500)
    return () => window.clearInterval(t)
  }, [waiting])

  if (!st) return null
  const check = () => {
    setMsg('Looking for a newer version…')
    api
      .updateCheck()
      .then((now) => {
        setSt(now)
        setMsg(now.available ? '' : now.problem ? '' : 'You have the newest version.')
      })
      .catch((e: ApiError) => setMsg(e.message))
  }
  // Installing restarts the program. When someone else is watching, the
  // server does not start but says who (409); the owner then decides.
  const install = (anyway: boolean) => {
    setInterrupts('')
    setMsg('Installing. Local Media restarts by itself; this takes about a minute.')
    setWaiting(st.current)
    api.updateInstall(anyway).catch((e: ApiError) => {
      setWaiting('')
      if (e.status === 409) {
        setMsg('')
        setInterrupts(e.message)
      } else setMsg(e.message)
    })
  }
  const undo = () => {
    setMsg('Going back. Local Media restarts by itself.')
    setWaiting(st.current)
    api.updateUndo().catch((e: ApiError) => {
      setMsg(e.message)
      setWaiting('')
    })
  }
  return (
    <section className="part" data-testid="updates">
      <h3>Updates</h3>
      <p>You have version {st.current}.</p>
      {!st.supported ? (
        <p className="dim">{st.whyNot}</p>
      ) : (
        <>
          {st.available && (
            <p className="ready">
              <span>Version {st.available} is available.</span>{' '}
              <button className="primary" onClick={() => install(false)} disabled={!!waiting}>
                Install it now
              </button>
            </p>
          )}
          {st.available && st.waiting && !waiting && !interrupts && (
            <Say kind="info" id="update-waiting">
              It is waiting for a quiet moment: it installs by itself as soon as nobody is watching.
              {(st.watching || []).length > 0 && ` Watching right now: ${st.watching.join(', ')}.`}
            </Say>
          )}
          {interrupts && (
            <Say kind="warn" role="alert" id="update-interrupts">
              <p>{interrupts}</p>
              <button onClick={() => install(true)}>Install anyway</button>{' '}
              <button onClick={() => setInterrupts('')}>Not now</button>
            </Say>
          )}
          {st.problem && <Say kind="warn">{st.problem}</Say>}
          {st.lastResult === 'failed' && <Say kind="bad">{st.lastProblem} Nothing was lost.</Say>}
          {st.lastResult === 'ok' && st.lastTo === st.current && (
            <p className="dim">
              Updated from {st.lastFrom}. Your library and what you have watched were backed up first.
            </p>
          )}
          <label className="check">
<input
                type="checkbox"
                checked={st.auto}
                onChange={(e) => api.setAutoUpdate(e.target.checked).then(load, () => undefined)}
              />
<span>Install new versions by themselves, when nobody is watching</span>
</label>
          <div className="ways-on">
            <button onClick={check} disabled={!!waiting || st.checking}>
              Look for a newer version
            </button>
            {st.canUndo && (
              <button className="textlink" onClick={undo} disabled={!!waiting}>
                Go back to version {st.lastFrom}
              </button>
            )}
          </div>
        </>
      )}
      {msg && <Say kind="info" role="status">{msg}</Say>}
    </section>
  )
}

const LANGUAGES: [string, string][] = [
  ['en', 'English'], ['no', 'Norwegian'], ['sv', 'Swedish'], ['da', 'Danish'], ['fi', 'Finnish'], ['de', 'German'],
  ['fr', 'French'], ['es', 'Spanish'], ['it', 'Italian'], ['pt', 'Portuguese'], ['nl', 'Dutch'], ['pl', 'Polish'],
  ['ja', 'Japanese'], ['ko', 'Korean'], ['zh', 'Chinese'],
]

// PlaybackCard holds each viewer's own sound and subtitle preferences, and
// says what this device and this PC can do: the facts behind every
// "why is this converting?".
function PlaybackCard() {
  const [prefs, setPrefs] = useState<Prefs | null>(null)
  const [diag, setDiag] = useState<Diagnostics | null>(null)
  const [msg, setMsg] = useState('')
  useEffect(() => {
    api.prefs().then(setPrefs).catch(() => undefined)
    api.diagnostics().then(setDiag).catch(() => undefined)
  }, [])
  if (!prefs) return null
  const save = (p: Prefs) => {
    setPrefs(p)
    api
      .setPrefs(p)
      .then(() => setMsg('Saved.'))
      .catch((e: ApiError) => setMsg(e.message))
  }
  const list = (m: Record<string, boolean> | undefined) =>
    Object.keys(m || {})
      .filter((k) => m![k])
      .join(', ') || 'none'
  return (
    <section className="part" data-testid="playback-card">
      <h3>Sound and subtitles</h3>
      <p className="dim">
        Your own choices, used wherever you sign in. What you pick while watching is remembered for that show or film.
      </p>
      <label className="field">
          <span>Sound in</span>
          <select data-testid="pref-sound" value={prefs.audioLang} onChange={(e) => save({ ...prefs, audioLang: e.target.value })}>
            <option value="">whatever the file marks as its main sound</option>
            {LANGUAGES.map(([code, name]) => (
              <option key={code} value={code}>
                {name}
              </option>
            ))}
          </select>
        </label>
      <label className="field">
          <span>Subtitles in</span>
          <select data-testid="pref-subtitles" value={prefs.subLang} onChange={(e) => save({ ...prefs, subLang: e.target.value })}>
            <option value="">the same language as the sound</option>
            {LANGUAGES.map(([code, name]) => (
              <option key={code} value={code}>
                {name}
              </option>
            ))}
          </select>
        </label>
      <label className="field">
          <span>Show subtitles</span>
          <select data-testid="pref-when" value={prefs.subs} onChange={(e) => save({ ...prefs, subs: e.target.value as Prefs['subs'] })}>
            <option value="auto">when the sound is in another language</option>
            <option value="always">always</option>
            <option value="off">never</option>
          </select>
        </label>
      {msg && <p className="dim" role="status">{msg}</p>}
      {diag && (
        <details className="how" data-testid="diagnostics">
          <summary>What this device can play</summary>
          <p>
            {diag.converter
              ? 'This PC can repackage files, and convert their sound, for devices that cannot play them as they are.'
              : 'This PC has no converter (ffmpeg was not found beside the program), so only files a device can play as they are will play.'}
            {diag.running > 0 && ` Being converted right now: ${diag.running}.`}
          </p>
          {diag.device ? (
            <ul>
              <li>File types it opens: {list(diag.device.containers)}</li>
              <li>Picture formats: {list(diag.device.video)}</li>
              <li>Sound formats: {list(diag.device.audio)}</li>
              <li>
                Repackaged video:{' '}
                {!diag.device.hls ? 'no' : builtInChunks() ? 'yes, built into this browser' : "yes, through the app's own player"}
              </li>
            </ul>
          ) : (
            <p className="dim">This device has not reported what it can play yet. Reload the page.</p>
          )}
          <p className="dim">The support bundle includes this list for each device that has signed in.</p>
        </details>
      )}
    </section>
  )
}
