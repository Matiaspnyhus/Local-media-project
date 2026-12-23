// What comes before the library: first-time setup, and signing in.
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type FormEvent } from 'react'
import { api, type ApiError, type Folders } from './api'
import { Entrance } from './brand'
import { useArrive } from './memory'

export function Setup({ onDone }: { onDone: () => void }) {
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [folder, setFolder] = useState('')
  const [listing, setListing] = useState<Folders | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const heading = useRef<HTMLHeadingElement>(null)
  useArrive(true, heading, '')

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

  // Opening a folder takes away the button that did it. The keyboard goes to
  // the first one of the new list, which leads back up, and which folder is
  // chosen by now is said.
  const folders = useRef<HTMLDivElement>(null)
  const went = useRef(false)
  const [chosen, setChosen] = useState('')
  const go = (path: string) => {
    went.current = true
    open(path)
  }
  useLayoutEffect(() => {
    if (!listing || !went.current) return
    went.current = false
    ;(folders.current?.querySelector<HTMLElement>('.up') || folders.current)?.focus()
    folders.current?.scrollTo(0, 0)
    setChosen(listing.path ? `Chosen: ${listing.path}` : 'No folder chosen')
  }, [listing])

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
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

  const missing = [!name && 'a user name', password.length < 8 && 'a password of at least 8 characters', !folder && 'a folder'].filter(Boolean) as string[]
  const needed = missing.length > 1 ? missing.slice(0, -1).join(', ') + ' and ' + missing[missing.length - 1] : missing[0]

  return (
    <Entrance wide>
      <form onSubmit={submit}>
        <h1 ref={heading} tabIndex={-1}>
          Set up Local Media
        </h1>
        <p className="lede">
          Two steps. Everything stays on this PC. Your video files are only read, never changed.
        </p>

        <section className="step">
          <h2>
            <span className="step-number">1.</span> Create your sign-in
          </h2>
          <div className="pair">
            <div>
              <label htmlFor="name">User name</label>
              <input id="name" type="text" autoComplete="username" value={name} onChange={(e) => setName(e.target.value)} required />
            </div>
            <div>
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
            </div>
          </div>
        </section>

        <section className="step">
          <h2>
            <span className="step-number">2.</span> Pick the folder with your videos
          </h2>
          <p className={folder ? 'picked chosen' : 'picked'} data-testid="picked-folder">
            {folder || 'No folder chosen yet'}
          </p>
          <p className="visually-hidden" role="status">
            {chosen}
          </p>
          <div className="folders" role="group" aria-label="Folders" tabIndex={-1} ref={folders}>
            {listing?.parent ? (
              <button type="button" className="up" onClick={() => go(listing.parent)}>
                ↑ Up one level
              </button>
            ) : listing?.path ? (
              <button type="button" className="up" onClick={() => go('')}>
                ↑ All drives and folders
              </button>
            ) : null}
            {listing?.dirs.map((d) => (
              <button type="button" key={d.path} onClick={() => go(d.path)}>
                <svg viewBox="0 0 20 16" aria-hidden="true">
                  <path d="M1 3a2 2 0 0 1 2-2h4.5l2 2.5H17a2 2 0 0 1 2 2V13a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2z" />
                </svg>
                {d.name}
              </button>
            ))}
            {listing && listing.dirs.length === 0 && <p className="dim">No folders inside this one.</p>}
          </div>
          <label htmlFor="folder">Or type the folder's path</label>
          <input id="folder" type="text" value={folder} onChange={(e) => setFolder(e.target.value)} autoCapitalize="none" spellCheck={false} />
        </section>

        {error && <p className="say bad" role="alert">{error}</p>}
        <button className="primary full" type="submit" disabled={missing.length > 0} aria-disabled={busy || undefined} aria-describedby="needed">
          {busy ? 'Setting up…' : 'Finish setup'}
        </button>
        <p className="dim needed" id="needed">
          {missing.length > 0 && `Still needed: ${needed}.`}
        </p>
      </form>
    </Entrance>
  )
}

export function Login({ onDone }: { onDone: () => void }) {
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [tries, setTries] = useState(0)
  const [mistyped, setMistyped] = useState(false)
  const [busy, setBusy] = useState(false)
  const heading = useRef<HTMLHeadingElement>(null)
  const secret = useRef<HTMLInputElement>(null)
  useArrive(true, heading, '')
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    setBusy(true)
    api
      .login(name, password)
      .then(onDone)
      .catch((err: ApiError) => {
        setError(err.message)
        setTries((n) => n + 1) // said anew, also when it says the same
        setMistyped(err.status === 401)
        setBusy(false)
        if (err.status === 401) secret.current?.focus()
      })
  }
  const wrong = mistyped || undefined
  return (
    <Entrance>
      <form onSubmit={submit}>
        <h1 ref={heading} tabIndex={-1}>
          Sign in to Local Media
        </h1>
        <p className="lede">Your films, on your own PC.</p>
        <label htmlFor="name">User name</label>
        <input
          id="name"
          type="text"
          autoComplete="username"
          autoCapitalize="none"
          value={name}
          onChange={(e) => setName(e.target.value)}
          aria-invalid={wrong}
          aria-describedby={wrong && 'sign-in-error'}
          required
        />
        <label htmlFor="password">Password</label>
        <input
          id="password"
          ref={secret}
          type="password"
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          aria-invalid={wrong}
          aria-describedby={wrong && 'sign-in-error'}
          required
        />
        <div role="alert">
          {error && (
            <div className="say bad" id="sign-in-error" key={tries}>
              <p>{error}</p>
              {mistyped && (
                <p className="say-more">
                  Use the ones chosen when Local Media was set up. In the password, capital letters count.
                </p>
              )}
            </div>
          )}
        </div>
        <button className="primary full" type="submit" aria-disabled={busy || undefined}>
          {busy ? 'Signing in…' : 'Sign in'}
        </button>
      </form>
    </Entrance>
  )
}
