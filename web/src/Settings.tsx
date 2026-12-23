// The cards inside the Settings drawer.
import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, type ApiError, type Diagnostics, type Prefs, type Settings, type UpdateStatus } from './api'
import { builtInChunks } from './caps'
import { Choice } from './Choice'
import { useHeld, useMessage } from './said'

export function SettingsCard({ onChanged }: { onChanged: () => void }) {
  const [st, setSt] = useState<Settings | null>(null)
  const [key, setKey] = useState('')
  const [, setMsg, said] = useMessage()
  const [busy, setBusy] = useState(false)
  const { part, heading } = useHeld()
  const load = useCallback(() => {
    api.settings().then(setSt).catch((e: ApiError) => setMsg(e.message))
  }, [setMsg])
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
    if (busy) return
    setBusy(true)
    setMsg('')
    api
      .setTmdbKey(key)
      .then(() => api.settings().catch(() => null))
      .then((now) => {
        // (All of it at once: the form goes away with the key that was in it.)
        if (now) setSt(now)
        setKey('')
        setMsg('Key saved. Looking up your films and shows now.')
      })
      .catch((err: ApiError) => setMsg(err.message))
      .then(() => setBusy(false))
  }
  const toggle = (on: boolean) => api.setOnline(on).then(load, (e: ApiError) => setMsg(e.message))
  const remove = () => api.setTmdbKey('').then(load, (e: ApiError) => setMsg(e.message))

  return (
    <div className="card" data-testid="settings" {...part}>
      <h3 {...heading}>Posters and descriptions from the internet</h3>
      <p className="dim">
        They come from TMDB, a free film and TV database. Only titles and years are sent, never file names or anything
        else about your PC. Your key stays on the PC with your films.
      </p>
      {st && st.tmdbKeySaved ? (
        <>
          <p>
            A TMDB key is saved. {st.lookups.found} found, {st.lookups.notFound} not found
            {st.lookups.pending > 0 ? `, ${st.lookups.pending} still to look up` : ''}.
          </p>
          {st.lookups.problem && <p className="say bad">Lookups stopped: {st.lookups.problem}.</p>}
          <label className="check">
            <input type="checkbox" checked={st.online} onChange={(e) => toggle(e.target.checked)} />
            <span>Look up new films and shows online</span>
          </label>
          <button onClick={remove}>Remove the key</button>
        </>
      ) : (
        <form onSubmit={save}>
          <label htmlFor="tmdbkey">TMDB API key (the short one, 32 letters and digits)</label>
          <input id="tmdbkey" type="password" autoComplete="off" value={key} onChange={(e) => setKey(e.target.value)} />
          <p>
            <button className="primary" type="submit" disabled={!key.trim()} aria-disabled={busy || undefined}>
              {busy ? 'Checking the key…' : 'Save key'}
            </button>
          </p>
        </form>
      )}
      {said}
    </div>
  )
}

export function UpdateCard() {
  const [st, setSt] = useState<UpdateStatus | null>(null)
  const [, setMsg, said] = useMessage()
  const { part, heading } = useHeld()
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
  }, [waiting, setMsg])

  if (!st) return null
  // (A button that waits is not switched off, or it would lose the keyboard.)
  const waits = !!waiting || undefined
  const check = () => {
    if (waiting || st.checking) return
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
    if (waiting) return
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
    if (waiting) return
    setMsg('Going back. Local Media restarts by itself.')
    setWaiting(st.current)
    api.updateUndo().catch((e: ApiError) => {
      setMsg(e.message)
      setWaiting('')
    })
  }
  return (
    <div className="card" data-testid="updates" {...part}>
      <h3 {...heading}>Updates</h3>
      <p>You have version {st.current}.</p>
      {!st.supported ? (
        <p className="dim">{st.whyNot}</p>
      ) : (
        <>
          {st.available && (
            <p className="offer">
              <strong>Version {st.available} is available.</strong>
              <button className="primary" onClick={() => install(false)} aria-disabled={waits}>
                Install it now
              </button>
            </p>
          )}
          {st.available && st.waiting && !waiting && !interrupts && (
            <p className="say" data-testid="update-waiting">
              It is waiting for a quiet moment: it installs by itself as soon as nobody is watching.
              {(st.watching || []).length > 0 && ` Watching right now: ${st.watching.join(', ')}.`}
            </p>
          )}
          {interrupts && (
            <div className="say warn" role="alert" data-testid="update-interrupts">
              <p>{interrupts}</p>
              <div className="buttons">
                <button onClick={() => install(true)}>Install anyway</button>
                <button onClick={() => setInterrupts('')}>Not now</button>
              </div>
            </div>
          )}
          {st.problem && <p className="say warn">{st.problem}</p>}
          {st.lastResult === 'failed' && <p className="say bad">{st.lastProblem} Nothing was lost.</p>}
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
          <div className="buttons">
            <button onClick={check} aria-disabled={waits || st.checking || undefined}>
              Look for a newer version
            </button>
            {st.canUndo && (
              <button className="quiet" onClick={undo} aria-disabled={waits}>
                Go back to version {st.lastFrom}
              </button>
            )}
          </div>
        </>
      )}
      {said}
    </div>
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
export function PlaybackCard() {
  const [prefs, setPrefs] = useState<Prefs | null>(null)
  const [diag, setDiag] = useState<Diagnostics | null>(null)
  const [, setMsg, said] = useMessage()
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
    <div className="card" data-testid="playback-card">
      <h3>Sound and subtitles</h3>
      <p className="dim">
        Your own choices, used wherever you sign in. What you pick while watching is remembered for that show or film.
      </p>
      <Choice
        name="Sound in"
        testid="pref-sound"
        value={prefs.audioLang}
        from={[['', 'whatever the file marks as its main sound'], ...LANGUAGES]}
        onPick={(audioLang) => save({ ...prefs, audioLang })}
      />
      <Choice
        name="Subtitles in"
        testid="pref-subtitles"
        value={prefs.subLang}
        from={[['', 'the same language as the sound'], ...LANGUAGES]}
        onPick={(subLang) => save({ ...prefs, subLang })}
      />
      <Choice
        name="Show subtitles"
        testid="pref-when"
        value={prefs.subs}
        from={[
          ['auto', 'when the sound is in another language'],
          ['always', 'always'],
          ['off', 'never'],
        ]}
        onPick={(subs) => save({ ...prefs, subs: subs as Prefs['subs'] })}
      />
      {said}
      {diag && (
        <details className="how" data-testid="diagnostics">
          <summary>What this device can play</summary>
          <p>
            {diag.converter
              ? 'The PC with your films can repackage them, and convert their sound or their picture, for devices that cannot play them as they are.'
              : 'The PC with your films has no converter (ffmpeg was not found beside the program), so only files a device can play as they are will play.'}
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
    </div>
  )
}
