import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, type ApiError, type Folders } from './api'
import { Mark, Message, Scene, Sign } from './Look'

export function CannotReach({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <Scene>
      <div className="welcome">
        <Mark className="big out" />
        <h1>Local Media is not answering</h1>
        <p>Is the PC switched on and awake, and is this device on the same Wi-Fi?</p>
        <p className="dim" role="alert">{message}</p>
        <button className="primary wide" onClick={onRetry}>Try again</button>
      </div>
    </Scene>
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

  const needed = [!name && 'a user name', password.length < 8 && 'a password of at least 8 characters', !folder && 'a folder'].filter(Boolean) as string[]
  const last = needed.pop()

  return (
    <Scene tall>
      <form className="setup" onSubmit={submit}>
        <header className="setup-head">
          <Mark className="big" />
          <h1>Set up Local Media</h1>
          <p>Two steps. Everything stays on this PC. Your video files are only read, never changed.</p>
        </header>

        <section className="credit">
          <h2><span className="step">1</span> Create your sign-in</h2>
          <div>
            <label htmlFor="name">User name</label>
            <input id="name" type="text" autoComplete="username" value={name} onChange={(e) => setName(e.target.value)} required />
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
        </section>

        <section className="credit">
          <h2><span className="step">2</span> Pick the folder with your videos</h2>
          <div>
            <p className={folder ? 'picked chosen' : 'picked'}>
              {folder && <Sign name="tick" />}
              <span>
                {folder && <span className="picked-label">Chosen folder </span>}
                <span data-testid="picked-folder">{folder || 'No folder chosen yet'}</span>
              </span>
            </p>
            <ul className="folders" aria-label="Folders">
              {listing?.path ? (
                <li>
                  <button type="button" onClick={() => open(listing.parent || '')}>
                    <Sign name="up" /> <span>{listing.parent ? 'Up one level' : 'All drives and folders'}</span>
                  </button>
                </li>
              ) : null}
              {listing?.dirs.map((d) => (
                <li key={d.path}>
                  <button type="button" onClick={() => open(d.path)}>
                    <Sign name="folder" /> <span>{d.name}</span> <Sign name="open" />
                  </button>
                </li>
              ))}
              {listing && listing.dirs.length === 0 && <li className="dim none">No folders inside this one.</li>}
            </ul>
            <label htmlFor="folder">Or type the folder's path</label>
            <input id="folder" type="text" value={folder} onChange={(e) => setFolder(e.target.value)} />
          </div>
        </section>

        <div className="credit finish">
          <span />
          <div>
            {error && <Message kind="error" role="alert">{error}</Message>}
            <button className="primary" type="submit" disabled={busy || !name || password.length < 8 || !folder} aria-describedby="needed">
              {busy ? 'Setting up…' : 'Finish setup'}
            </button>
            <p className="dim" id="needed">
              {last && !busy ? `Still needed: ${needed.length ? needed.join(', ') + ' and ' : ''}${last}.` : ''}
            </p>
          </div>
        </div>
      </form>
    </Scene>
  )
}

export function Login({ onDone }: { onDone: () => void }) {
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    api
      .login(name, password)
      .then(onDone)
      .catch((err: ApiError) => {
        setError(err.message)
        setBusy(false)
      })
  }
  const wrong = error ? { 'aria-invalid': true, 'aria-describedby': 'signin-problem' } : {}
  return (
    <Scene>
      <form className="welcome" onSubmit={submit}>
        <Mark className="big" />
        <h1>Sign in to Local Media</h1>
        <p className="dim">Your own films and shows, from the PC at home.</p>
        <label htmlFor="name">User name</label>
        <input id="name" type="text" autoComplete="username" autoCapitalize="none" value={name} onChange={(e) => setName(e.target.value)} required {...wrong} />
        <label htmlFor="password">Password</label>
        <input id="password" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required {...wrong} />
        {error && <Message kind="error" role="alert" id="signin-problem">{error}</Message>}
        <button className="primary wide" type="submit" disabled={busy}>
          {busy ? 'Signing in…' : 'Sign in'}
        </button>
      </form>
    </Scene>
  )
}
