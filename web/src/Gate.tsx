import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { api, type ApiError, type Folders } from './api'
import { Mark, Say, Sign } from './parts'

// Gate is the frame of every page seen before the library: what this is on
// one side, what to do on the other.
export function Gate({ children, line }: { children: ReactNode; line?: string }) {
  return (
    <main className="gate">
      <div className="gate-name">
        <Mark />
        <p className="gate-word">Local Media</p>
        <p className="dim">{line || 'Your films, on your own PC.'}</p>
      </div>
      {children}
    </main>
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
  const missing = [!name && 'a user name', password.length < 8 && 'a password of at least 8 characters', !folder && 'a folder'].filter(Boolean) as string[]
  const needed = missing.length > 1 ? missing.slice(0, -1).join(', ') + ' and ' + missing[missing.length - 1] : missing[0]

  return (
    <main className="setup">
      <form onSubmit={submit}>
        <header className="setup-head">
          <Mark />
          <div>
            <h1>Set up Local Media</h1>
            <p className="dim">Two steps. Everything stays on this PC. Your video files are only read, never changed.</p>
          </div>
        </header>

        <div className="steps">
          <section>
            <h2>
              <span className={name && password.length >= 8 ? 'step done' : 'step'}>1.</span> Create your sign-in
            </h2>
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
            <p className="dim small">You use the same name and password on your phone, TV and other devices.</p>
          </section>

          <section>
            <h2>
              <span className={folder ? 'step done' : 'step'}>2.</span> Pick the folder with your videos
            </h2>
            <p className={folder ? 'picked yes' : 'picked'} role="status">
              {folder && <Sign of="check" />}
              <span>
                {folder && 'Chosen: '}
                <span data-testid="picked-folder">{folder || 'No folder chosen yet'}</span>
              </span>
            </p>
            <ul className="folders" aria-label="Folders">
              {listing?.parent ? (
                <li>
                  <button type="button" onClick={() => open(listing.parent)}>
                    <Sign of="up" /> Up one level
                  </button>
                </li>
              ) : listing?.path ? (
                <li>
                  <button type="button" onClick={() => open('')}>
                    <Sign of="up" /> All drives and folders
                  </button>
                </li>
              ) : null}
              {listing?.dirs.map((d) => (
                <li key={d.path}>
                  <button type="button" onClick={() => open(d.path)}>
                    <Sign of="folder" /> <span>{d.name}</span> <Sign of="open" />
                  </button>
                </li>
              ))}
              {listing && listing.dirs.length === 0 && <li className="dim none">No folders inside this one.</li>}
            </ul>
            <label htmlFor="folder">Or type the folder's path</label>
            <input id="folder" type="text" autoCapitalize="none" value={folder} onChange={(e) => setFolder(e.target.value)} />
          </section>
        </div>

        {error && <Say kind="bad" role="alert">{error}</Say>}
        <div className="setup-end">
          <button className="primary" type="submit" aria-describedby="needed" disabled={busy || !!missing.length}>
            {busy ? 'Setting up…' : 'Finish setup'}
          </button>
          <p className="dim" id="needed">
            {needed ? `Still needed: ${needed}.` : busy ? 'Looking through the folder for films and shows.' : 'Ready.'}
          </p>
        </div>
      </form>
    </main>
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
  const wrong = error ? { 'aria-invalid': true, 'aria-describedby': 'wrong' } : {}
  return (
    <Gate>
      <form className="gate-form" onSubmit={submit}>
        <h1>Sign in to Local Media</h1>
        <label htmlFor="name">User name</label>
        <input id="name" type="text" autoComplete="username" autoCapitalize="none" {...wrong} value={name} onChange={(e) => setName(e.target.value)} required />
        <label htmlFor="password">Password</label>
        <input id="password" type="password" autoComplete="current-password" {...wrong} value={password} onChange={(e) => setPassword(e.target.value)} required />
        <div id="wrong">
          {error && (
            <Say kind="bad" role="alert">
              <p>{error}</p>
              <p className="dim small">Use the ones chosen when Local Media was set up on the PC.</p>
            </Say>
          )}
        </div>
        <button className="primary wide" type="submit" disabled={busy}>
          Sign in
        </button>
      </form>
    </Gate>
  )
}
