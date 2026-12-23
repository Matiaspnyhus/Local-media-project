import { useCallback, useEffect, useRef, useState } from 'react'
import { api, type ApiError, type State } from './api'
import { measureCaps } from './caps'
import { Loading, Login, Setup, Trouble } from './Gate'
import { Library, type Shelves } from './Library'
import { leavePlace, newVisit, visitNow } from './places'
import { listenToRemote } from './remote'
import { PlaybackCard, SettingsCard, UpdateCard } from './SettingsCards'
import { Connect, Nav, Sheet, Tools, type Place } from './Shell'
import { ShowPage } from './ShowPage'
import { Watch, type About } from './Watch'

type Screen = { name: Place } | { name: 'watch' | 'show'; id: string }

function screenFromLocation(): Screen {
  const path = window.location.pathname
  const m = path.match(/^\/(watch|show)\/([0-9a-f]{32})$/)
  if (m) return { name: m[1] as 'watch' | 'show', id: m[2] }
  return { name: path === '/films' ? 'films' : path === '/shows' ? 'shows' : 'home' }
}

const NOTHING: Shelves = { home: null, movies: null, shows: null }

export function App() {
  const [state, setState] = useState<State | null>(null)
  const [error, setError] = useState('')

  const refresh = useCallback(() => {
    api
      .state()
      .then((s) => {
        setState(s)
        setError('')
      })
      .catch((e: ApiError) => setError(e.message))
  }, [])
  useEffect(refresh, [refresh])
  useEffect(listenToRemote, [])

  // Tell the server what this browser can play, once per visit, so it can
  // mark the files that will not play here.
  const signedIn = !!state?.user
  const [capsSent, setCapsSent] = useState(false)
  useEffect(() => {
    if (!signedIn) return setCapsSent(false)
    measureCaps()
      .then((caps) => api.capabilities(caps))
      .catch(() => undefined)
      .then(() => setCapsSent(true))
  }, [signedIn])

  if (error) return <Trouble message={error} onRetry={refresh} />
  if (!state) return <Loading />
  if (!state.setupDone) return <Setup onDone={refresh} />
  if (!state.user) return <Login onDone={refresh} />
  if (!capsSent) return <Loading />
  return <Inside state={state} onSignedOut={refresh} />
}

// Inside is the app once somebody is signed in: the way around, the pages,
// and the lists they share. The lists are kept while a film is open, so
// that coming back finds the page as it was left.
function Inside({ state, onSignedOut }: { state: State; onSignedOut: () => void }) {
  const [screen, setScreen] = useState<Screen>(screenFromLocation)
  const [visit, setVisit] = useState(() => {
    if (!window.history.state?.visit) window.history.replaceState({ visit: newVisit() }, '')
    return visitNow()
  })
  const [shelves, setShelves] = useState<Shelves>(NOTHING)
  const [trouble, setTrouble] = useState('')
  const [query, setQuery] = useState('')
  const [sheet, setSheet] = useState<'' | 'settings' | 'connect'>('')
  const [urls, setUrls] = useState<string[]>([])
  const [note, setNote] = useState('')
  const isOwner = state.user?.role === 'owner'

  // --- moving between pages
  const visitRef = useRef(visit)
  const opened = useRef('') // the film, show or episode that was pressed last on this page
  useEffect(() => {
    window.history.scrollRestoration = 'manual'
    const onClick = (e: MouseEvent) => {
      opened.current = (e.target as Element).closest?.('[data-key]')?.getAttribute('data-key') || ''
    }
    const arrive = () => {
      opened.current = ''
      visitRef.current = visitNow()
      setVisit(visitRef.current)
      setScreen(screenFromLocation())
      setSheet('')
    }
    const onPop = () => {
      leavePlace(visitRef.current, '')
      if (!window.history.state?.visit) window.history.replaceState({ visit: newVisit() }, '')
      arrive()
    }
    document.addEventListener('click', onClick, true)
    window.addEventListener('popstate', onPop)
    return () => {
      document.removeEventListener('click', onClick, true)
      window.removeEventListener('popstate', onPop)
    }
  }, [])
  const go = (s: Screen) => {
    leavePlace(visitRef.current, opened.current)
    visitRef.current = newVisit()
    window.history.pushState({ visit: visitRef.current }, '', s.name === 'home' ? '/' : 'id' in s ? `/${s.name}/${s.id}` : `/${s.name}`)
    setVisit(visitRef.current)
    setScreen(s)
    setSheet('')
  }
  const goPlace = (p: Place) => {
    setQuery('')
    if (screen.name === p) {
      setSheet('')
      window.scrollTo(0, 0)
    } else go({ name: p })
  }
  const back = () => (window.history.length > 1 ? window.history.back() : go({ name: 'home' }))
  const play = (id: string) => go({ name: 'watch', id })

  // --- the lists
  const load = useCallback(() => {
    const fail = (e: ApiError) => (e.status === 401 ? onSignedOut() : setTrouble(e.message))
    api.home().then((home) => setShelves((s) => ({ ...s, home }))).catch(fail)
    api.movies().then((r) => setShelves((s) => ({ ...s, movies: r.items }))).catch(fail)
    api.shows().then((r) => setShelves((s) => ({ ...s, shows: r.shows }))).catch(fail)
  }, [onSignedOut])
  const watching = screen.name === 'watch'
  const loaded = useRef(false)
  useEffect(() => {
    if (watching && loaded.current) return
    loaded.current = true
    load()
  }, [watching, visit, load])
  useEffect(() => {
    api.connect().then((r) => setUrls(r.urls)).catch(() => undefined)
  }, [])
  // While files are still being inspected, look again every few seconds.
  const { home } = shelves
  const pending = (home?.inspection.available ? home.inspection.pending : 0) + (home?.lookups.on ? home.lookups.pending : 0)
  useEffect(() => {
    if (!pending || watching) return
    const t = window.setTimeout(load, 4000)
    return () => window.clearTimeout(t)
  }, [pending, home, watching, load])

  // --- the jobs that are done now and then
  const rescan = () => {
    setNote('Looking for new files…')
    api
      .scan()
      .then((r) => {
        const moved = r.scan.moved ? `, ${r.scan.moved} moved or renamed` : ''
        setNote(`Found ${r.scan.total} video files (${r.scan.added} new${moved}).`)
        load()
      })
      .catch((e: ApiError) => setNote(e.message))
  }
  useEffect(() => {
    if (!note || note.endsWith('…')) return
    const t = window.setTimeout(() => setNote(''), 12000)
    return () => window.clearTimeout(t)
  }, [note])
  const signOut = () => api.logout().then(onSignedOut, onSignedOut)

  // --- the sheet over the page
  const opener = useRef<HTMLElement | null>(null)
  const openSheet = (which: 'settings' | 'connect') => {
    opener.current = document.activeElement as HTMLElement | null
    setSheet(which)
  }
  const closeSheet = useCallback((refocus: boolean) => {
    setSheet('')
    if (!refocus) return
    window.setTimeout(() => {
      const el = opener.current && opener.current.isConnected && opener.current !== document.body ? opener.current : document.querySelector<HTMLElement>('[data-nav=settings]')
      el?.focus()
    }, 0)
  }, [])

  // --- the name in the browser's tab
  const id = 'id' in screen ? screen.id : ''
  const about = aboutItem(shelves, id)
  const pageName = screen.name === 'films' ? 'Films' : screen.name === 'shows' ? 'Shows' : id ? about?.title : ''
  useEffect(() => {
    document.title = pageName ? `${pageName} - Local Media` : 'Local Media'
  }, [pageName])

  const place: Place = screen.name === 'show' ? 'shows' : screen.name === 'watch' ? 'home' : screen.name
  const tools = <Tools isOwner={isOwner} onConnect={() => openSheet('connect')} onScan={rescan} onSignOut={signOut} />

  if (screen.name === 'watch') return <Watch key={screen.id} id={screen.id} visit={visit} about={about} onBack={back} onSignedOut={onSignedOut} />
  return (
    <div className="shell">
      <Nav
        place={place}
        films={shelves.movies?.length}
        shows={shelves.shows?.length}
        settingsOpen={sheet === 'settings'}
        onGo={goPlace}
        onSettings={() => (sheet === 'settings' ? closeSheet(true) : openSheet('settings'))}
      />
      {sheet === 'settings' && (
        <Sheet title="Settings" onClose={closeSheet}>
          <PlaybackCard />
          {isOwner && <SettingsCard onChanged={load} />}
          {isOwner && <UpdateCard />}
          <section className="group">
            <h2>This device and the PC</h2>
            {tools}
          </section>
        </Sheet>
      )}
      {sheet === 'connect' && (
        <Sheet title="Open on a phone, tablet or TV" onClose={closeSheet}>
          <Connect urls={urls} />
        </Sheet>
      )}
      {screen.name === 'show' ? (
        <ShowPage key={screen.id} id={screen.id} visit={visit} onBack={back} onPlay={play} onSignedOut={onSignedOut} />
      ) : (
        <Library
          key={visit}
          state={state}
          place={place}
          visit={visit}
          shelves={shelves}
          error={trouble}
          query={query}
          onQuery={setQuery}
          onOpen={play}
          onShow={(showId) => go({ name: 'show', id: showId })}
          onGo={goPlace}
          onConnect={() => openSheet('connect')}
          onScan={rescan}
          onSignOut={signOut}
        />
      )}
      <div className="note" role="status">
        {note && <p>{note}</p>}
      </div>
    </div>
  )
}

// aboutItem finds what the lists already say about a film, show or episode.
function aboutItem({ home, movies, shows }: Shelves, id: string): About | undefined {
  if (!id) return undefined
  const show = shows?.find((s) => s.id === id)
  if (show) return { id, has: show.poster, title: show.title, year: show.year }
  const film = movies?.find((m) => m.id === id)
  if (film) return { id, has: film.poster, title: film.title, year: film.year }
  const ep = [...(home?.continue || []), ...(home?.nextUp || [])].find((e) => e.id === id)
  const of = ep && shows?.find((s) => s.id === ep.showId)
  return of && { id: of.id, has: of.poster, title: of.title, year: of.year }
}
