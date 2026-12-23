import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { api, type ApiError, type Folders } from './api'
import { FolderIcon, Mark, NextIcon, Room, TickIcon, WarnIcon } from './icons'

// Threshold is the frame of every page before the library: a card on the
// wall, and the room it hangs in.
function Threshold({ children, long }: { children: ReactNode; long?: boolean }) {
  return (
    <main className={long ? 'threshold long' : 'threshold'}>
      <div className="threshold-card">{children}</div>
      <Room />
    </main>
  )
}

function Brand() {
  return (
    <p className="brand">
      <Mark />
      Local Media
    </p>
  )
}

export function Loading() {
  return (
    <main className="loading">
      <div role="status">
        <Mark />
        <p className="dim">Loading…</p>
      </div>
    </main>
  )
}

export function Trouble({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <Threshold>
      <Brand />
      <h1>Cannot reach your PC</h1>
      <p>Is it switched on and awake, and is this device on the same Wi-Fi?</p>
      <p className="say bad" role="alert">
        <WarnIcon />
        <span>{message}</span>
      </p>
      <button className="primary wide" onClick={onRetry}>
        Try again
      </button>
    </Threshold>
  )
}

export function Setup({ onDone }: { onDone: () => void }) {
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [folder, setFolder] = useState('')
  const [listing, setListing] = useState<Folders | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const open = useCallback((path: string) => {
    api
      .setupFolders(path)
      .then((l) => {
        setListing(l)
        setFolder(l.path)
        setError('')
      })
      .catch((e: ApiError) => setError(e.message))
  }, [])
  useEffect(() => open(''), [open])

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    api
      .setup(name, password, folder)
      .then(onDone)
      .catch((err: ApiError) => {
        setError(err.message)
        setBusy(false)
      })
  }
  const missing = [
    !name && 'a user name',
    password.length < 8 && 'a password of at least 8 characters',
    !folder && 'a folder',
  ].filter(Boolean) as string[]

  return (
    <Threshold long>
      <form onSubmit={submit}>
        <Brand />
        <h1>Set up Local Media</h1>
        <p>Two steps. Everything stays on this PC. Your video files are only read, never changed.</p>

        <section className="step">
          <h2>
            <span className={name && password.length >= 8 ? 'number done' : 'number'}>{name && password.length >= 8 ? <TickIcon /> : '1'}</span>
            Create your sign-in
          </h2>
          <label htmlFor="name">User name</label>
          <input id="name" type="text" autoComplete="username" autoCapitalize="none" value={name} onChange={(e) => setName(e.target.value)} required />
          <label htmlFor="password">Password (at least 8 characters)</label>
          <input
            id="password"
            type="password"
            autoComplete="new-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            minLength={8}
            required
          />
        </section>

        <section className="step">
          <h2>
            <span className={folder ? 'number done' : 'number'}>{folder ? <TickIcon /> : '2'}</span>
            Pick the folder with your videos
          </h2>
          <p className={folder ? 'picked chosen' : 'picked'} data-testid="picked-folder">
            {folder || 'No folder chosen yet'}
          </p>
          <ul className="folders" aria-label="Folders">
            {listing?.parent ? (
              <li>
                <button type="button" onClick={() => open(listing.parent)}>
                  ↑ Up one level
                </button>
              </li>
            ) : listing?.path ? (
              <li>
                <button type="button" onClick={() => open('')}>
                  ↑ All drives and folders
                </button>
              </li>
            ) : null}
            {listing?.dirs.map((d) => (
              <li key={d.path}>
                <button type="button" onClick={() => open(d.path)}>
                  <FolderIcon />
                  <span>{d.name}</span>
                  <NextIcon />
                </button>
              </li>
            ))}
            {listing && listing.dirs.length === 0 && <li className="dim none">No folders inside this one.</li>}
          </ul>
          <label htmlFor="folder">Or type the folder's path</label>
          <input id="folder" type="text" autoCapitalize="none" value={folder} onChange={(e) => setFolder(e.target.value)} />
        </section>

        {error && (
          <p className="say bad" role="alert">
            <WarnIcon />
            <span>{error}</span>
          </p>
        )}
        <button className="primary wide" type="submit" aria-describedby="missing" disabled={busy || missing.length > 0}>
          {busy ? 'Setting up…' : 'Finish setup'}
        </button>
        <p className="dim missing" id="missing">
          {missing.length > 0 && `Still needed: ${missing.join(', ').replace(/, ([^,]*)$/, ' and $1')}.`}
        </p>
      </form>
    </Threshold>
  )
}

export function Login({ onDone }: { onDone: () => void }) {
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const box = useRef<HTMLInputElement | null>(null)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    api
      .login(name, password)
      .then(onDone)
      .catch((err: ApiError) => {
        setError(err.message)
        setBusy(false)
        box.current?.focus()
      })
  }
  const wrong = error ? { 'aria-invalid': true, 'aria-describedby': 'signin-error' } : {}
  return (
    <Threshold>
      <form onSubmit={submit}>
        <Brand />
        <h1>Sign in to Local Media</h1>
        <p className="dim">Your own films, on your own PC.</p>
        <label htmlFor="name">User name</label>
        <input id="name" type="text" autoComplete="username" autoCapitalize="none" value={name} onChange={(e) => setName(e.target.value)} required {...wrong} />
        <label htmlFor="password">Password</label>
        <input id="password" ref={box} type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required {...wrong} />
        {error && (
          <div className="say bad">
            <WarnIcon />
            <div id="signin-error">
              <p role="alert">{error}</p>
              <p className="dim">Use the ones chosen when Local Media was set up.</p>
            </div>
          </div>
        )}
        <button className="primary wide" type="submit" disabled={busy}>
          {busy ? 'Signing in…' : 'Sign in'}
        </button>
      </form>
    </Threshold>
  )
}
