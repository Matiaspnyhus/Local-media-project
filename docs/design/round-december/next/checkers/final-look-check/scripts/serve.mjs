// serve.mjs <bin> <port> <name>: starts the program with the camera's made-up
// library, sets it up once (part-watched like the camera does), and leaves it
// running until this process is stopped. Writes its own pid and the program's
// into <name>.pid.
import { spawn } from 'node:child_process'
import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
const [, , bin, port, name] = process.argv
const S = '/tmp/claude-0/s/468649698126/scratchpad/final-look-check'
const LIB = '/tmp/claude-0/s/468649698126/scratchpad/look.Gioe2t/tmp/localmedia-look'

const library = join(LIB, 'library-5cf4f7fb13', 'films')
const data = join(S, 'data-' + name)
const fresh = !existsSync(data)
mkdirSync(data, { recursive: true })
const p = spawn(bin, ['--data', data, '--port', port, '--no-browser', '--no-tray', '--no-update'], { stdio: ['ignore', 'inherit', 'inherit'], env: { ...process.env, LOCALMEDIA_OPEN_RECORD: join(data, 'opened.txt') } })
writeFileSync(join(S, name + '.pid'), `${process.pid} ${p.pid}\n`)
p.on('exit', (c) => process.exit(c || 0))
const end = () => p.kill()
process.on('SIGTERM', end)
process.on('SIGINT', end)
const base = `http://localhost:${port}`
const wait = (ms) => new Promise((r) => setTimeout(r, ms))
for (let i = 0; i < 100; i++) {
  await wait(100)
  if ((await fetch(base + '/health').then((r) => r.ok, () => false))) break
}
let cookie = ''
async function api(method, path, body) {
  const r = await fetch(base + path, { method, headers: { 'X-Requested-With': 'localmedia', 'Content-Type': 'application/json', cookie }, ...(body ? { body: JSON.stringify(body) } : {}) })
  const set = r.headers.get('set-cookie')
  if (set) cookie = set.split(';')[0]
  if (!r.ok) throw new Error(`${method} ${path} ${r.status} ${await r.text()}`)
  return r.json()
}
const who = { name: 'owner', password: 'a good password' }
if (fresh) {
  await api('POST', '/api/setup', { ...who, folder: library })
  await api('POST', '/api/login', who)
  for (let i = 0; i < 400; i++) {
    const { inspection } = await api('GET', '/api/home')
    if (!inspection.pending) break
    await wait(500)
  }
  const movies = (await api('GET', '/api/movies')).items
  const shows = (await api('GET', '/api/shows')).shows
  const watched = async (it, part) => {
    await api('PUT', `/api/items/${it.id}/progress`, { positionMs: Math.round(it.durationMs * part), durationMs: it.durationMs })
    await wait(1100)
  }
  const film = (t) => movies.find((m) => m.title === t)
  const eps = async (t) => (await api('GET', '/api/shows/' + shows.find((s) => s.title === t).id)).seasons.flatMap((s) => s.episodes)
  await watched(film('Nine Winters'), 1)
  await watched(film('Paper Harbour'), 1)
  await watched((await eps('Allotment Wars'))[0], 1)
  for (const e of (await eps('The Tide Office')).slice(0, 3)) await watched(e, 1)
  await watched(film('Kestrel Down'), 0.12)
  await watched(film("The Unlikely Correspondence of Margaret Thistlewood and the Clockmaker's Apprentice"), 0.64)
  const north = await eps('Northbound')
  await watched(north[0], 1)
  await watched(north[1], 0.35)
  await watched(film('Everyone at the Table Is Lying'), 0.4)
}
console.log('ready', library)
setInterval(() => {}, 1 << 30)
