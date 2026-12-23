#!/usr/bin/env python3
"""Writes down what a published version leaves behind on a PC, so that every
later version can be tried on it (see left_by_test.go, which reads the two
files this makes for each version).

    left-by.py PROGRAM VERSION WORKDIR

PROGRAM is the published program, for instance built from its commit, and
VERSION its name ("v0.3.1"). It is run on a small library of films that this
script makes in WORKDIR (all names are invented), somebody signs in on three
devices and watches a few things, and what remains is kept here:

    VERSION.db.gz   its database, with LIBRARY in place of the folder's path
    VERSION.json    the sign-ins; the place and the mark of every film; and
                    for everything the version's page asks the server, and
                    everything another program on the PC asks, which fields
                    the answer has and of what kind they are

Do this once for each version that is published, and add the version to the
list in left_by_test.go. It needs ffmpeg and takes about a minute.
"""
import concurrent.futures, gzip, http.cookiejar, json, os, random, shutil, signal, sqlite3, subprocess, sys, time, urllib.request

PROGRAM, VERSION, WORK = os.path.abspath(sys.argv[1]), sys.argv[2], os.path.abspath(sys.argv[3])
HERE, PORT = os.path.dirname(os.path.abspath(__file__)), 18747
FILMS, DATA, BASE = os.path.join(WORK, 'films'), os.path.join(WORK, VERSION), f'http://localhost:{PORT}'
PASSWORD = 'a good password'


def film(path, seconds, picture='h264', sound='aac', sounds=1, extra=()):
    out = os.path.join(FILMS, path)
    if os.path.exists(out):
        return
    os.makedirs(os.path.dirname(out), exist_ok=True)
    pictures = {'h264': ['libx264', '-preset', 'ultrafast', '-crf', '36', '-pix_fmt', 'yuv420p', '-g', '48'],
                'mpeg4': ['mpeg4', '-q:v', '12', '-g', '100'],
                'hevc10': ['libx265', '-preset', 'ultrafast', '-crf', '36', '-pix_fmt', 'yuv420p10le', '-x265-params', 'log-level=none']}
    subprocess.run(['ffmpeg', '-hide_banner', '-loglevel', 'error', '-nostdin', '-y',
                    '-f', 'lavfi', '-i', f'testsrc2=size=160x90:rate=24:duration={seconds}',
                    '-f', 'lavfi', '-i', f'sine=frequency={random.randint(200, 900)}:duration={seconds}',
                    '-map', '0:v', *['-map', '1:a'] * sounds, '-c:v', *pictures[picture],
                    '-c:a', {'mp3': 'libmp3lame'}.get(sound, sound), '-b:a', '64k', *extra, out], check=True)


def library():
    list_ = [('Filmer/Blue Harbour (2011)/Blue Harbour (2011).mkv', 120), ('Filmer/Blue Harbour (2011)/Blue Harbour (2011)-trailer.mkv', 20),
             ('Filmer/The Long Winter (1998).mp4', 100), ('Filmer/Paper Moon Rising (2019)/Paper Moon Rising (2019) CD1.avi', 60, 'mpeg4', 'mp3'),
             ('Filmer/Paper Moon Rising (2019)/Paper Moon Rising (2019) CD2.avi', 70, 'mpeg4', 'mp3'), ('DVD/Copper Lane.mkv', 80, 'h264', 'ac3'),
             ('4K/Night Train (2020).mkv', 60, 'hevc10', 'ac3'),
             ('Filmer/Three Voices (2014).mkv', 90, 'h264', 'ac3', 3, ('-metadata:s:a:0', 'language=eng', '-metadata:s:a:1', 'language=ger',
                                                                      '-metadata:s:a:2', 'language=eng', '-metadata:s:a:2', 'title=Commentary'))]
    list_ += [(f'Egne/Sommerferie 2019/IMG_000{i}.MOV', 10 + 2 * i) for i in (1, 2, 3)]
    list_ += [(f'Egne/Kreta 2017 - dag {i}.mp4', 18 + 2 * i) for i in (1, 2, 3)]
    list_ += [(f'Serier/Kystvakten/Sesong 1/Episode {i}.mkv', 60 + i) for i in (1, 2, 3, 4)]
    list_ += [(f'TV/Good Show/Season 01/Good Show - S01E0{i}.mkv', 60 + i, 'h264', 'ac3') for i in range(1, 7)]
    list_ += [(f'TV/Good Show/Season 02/Good Show - S02E0{i}.mkv', 70 + i, 'h264', 'ac3') for i in (1, 2)]
    list_ += [(f'TV/The Desk ({y})/Season 1/The Desk ({y}) - S01E0{i}.mkv', 50 + i + y - 2001) for y in (2001, 2005) for i in (1, 2)]
    with concurrent.futures.ThreadPoolExecutor(3) as pool:
        list(pool.map(lambda f: film(*f), list_))
    words = '1\n00:00:01,000 --> 00:00:50,000\nSnow again\n\n2\n00:00:50,000 --> 00:01:39,000\nStill snow\n'
    for name, content in (('Filmer/The Long Winter (1998).en.srt', words.encode()), ('Filmer/Broken Thing (2000).mkv', random.Random(5).randbytes(200000))):
        if not os.path.exists(os.path.join(FILMS, name)):
            open(os.path.join(FILMS, name), 'wb').write(content)


class Device:
    """A browser, or another program, with its own sign-in."""

    def __init__(self, calls_itself):
        self.name, self.jar = calls_itself, http.cookiejar.CookieJar()
        self.opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(self.jar))

    def ask(self, method, path, body=None):
        r = urllib.request.Request(BASE + path, method=method, data=None if body is None else json.dumps(body).encode(),
                                   headers={'X-Requested-With': 'localmedia', 'Content-Type': 'application/json', 'User-Agent': self.name, 'Origin': BASE})
        with self.opener.open(r, timeout=60) as answer:
            return json.loads(answer.read())


def shape(v):
    if isinstance(v, dict):
        return {k: shape(x) for k, x in v.items()}
    if isinstance(v, list):
        return [together([shape(x) for x in v])] if v else []
    return 'nothing' if v is None else 'yes/no' if isinstance(v, bool) else 'number' if isinstance(v, (int, float)) else 'text'


def together(shapes):
    """What several entries of a list have in common. A field that only some of them have gets a question mark."""
    if all(isinstance(s, dict) for s in shapes):
        out = {}
        for k in dict.fromkeys(k for s in shapes for k in s):
            have = [s[k] for s in shapes if k in s]
            out[k if len(have) == len(shapes) else k + '?'] = together(have)
        return out
    if all(isinstance(s, list) for s in shapes):
        return [together([x for s in shapes for x in s])] if any(shapes) else []
    return ([s for s in shapes if s != 'nothing'] or ['nothing'])[0]


def query(sql, *args):
    c = sqlite3.connect(f'file:{DATA}/localmedia.db?mode=ro', uri=True)
    try:
        return c.execute(sql, args).fetchall()
    finally:
        c.close()


library()
assert not os.path.exists(DATA), DATA + ' is there already'
os.makedirs(DATA)
program = subprocess.Popen([PROGRAM, '--data', DATA, '--port', str(PORT), '--no-browser', '--no-tray', '--no-update'],
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
try:
    pc = Device('Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36')
    phone = Device('Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1')
    other = Device('Another program/1.0')
    for _ in range(300):
        try:
            pc.ask('GET', '/health')
            break
        except OSError:
            time.sleep(.1)
    answers = {'GET /health': shape(pc.ask('GET', '/health'))}
    pc.ask('POST', '/api/setup', {'name': 'owner', 'password': PASSWORD, 'folder': FILMS})
    for d in (phone, other):
        answers['POST /api/login'] = shape(d.ask('POST', '/api/login', {'name': 'owner', 'password': PASSWORD}))
    for d, plays in ((pc, False), (phone, True)):
        d.ask('POST', '/api/capabilities', {'hls': True, 'containers': {'mp4': True, 'mov': True, 'matroska': not plays, 'webm': True},
                                            'video': {'h264': True, 'hevc': plays, 'hevc10': plays},
                                            'audio': {'aac': True, 'mp3': True, 'ac3': plays, 'eac3': plays}})
    while query('SELECT count(*) FROM files WHERE probed=0')[0][0]:
        time.sleep(.2)

    def item(path):
        return query('SELECT v.item_id, f.duration_ms FROM files f JOIN versions v ON v.id=f.version_id WHERE f.rel_path=?', path)[0]

    def watch(device, path, part):
        i, length = item(path)
        device.ask('POST', f'/api/items/{i}/play', {})
        answers['PUT /api/items/{id}/progress'] = shape(device.ask('PUT', f'/api/items/{i}/progress', {'positionMs': int(length * part), 'durationMs': length}))
        time.sleep(1.05)  # which was watched last is known to the second

    for n in (1, 2, 3, 4):
        watch(phone, f'TV/Good Show/Season 01/Good Show - S01E0{n}.mkv', 1)
    watch(phone, 'TV/Good Show/Season 01/Good Show - S01E05.mkv', .5)
    watch(pc, 'Filmer/The Long Winter (1998).mp4', .3)
    watch(phone, 'Filmer/Blue Harbour (2011)/Blue Harbour (2011).mkv', .97)
    watch(phone, 'Serier/Kystvakten/Sesong 1/Episode 1.mkv', 1)
    watch(phone, 'Serier/Kystvakten/Sesong 1/Episode 2.mkv', .4)
    watch(pc, 'TV/The Desk (2005)/Season 1/The Desk (2005) - S01E01.mkv', 1)
    watch(phone, '4K/Night Train (2020).mkv', .6)
    voices = item('Filmer/Three Voices (2014).mkv')[0]
    answers['PUT /api/items/{id}/choice'] = shape(phone.ask('PUT', f'/api/items/{voices}/choice', {'audioLang': 'ger', 'subLang': '', 'subsOn': False, 'audioIndex': 1, 'subKey': ''}))
    answers['PUT /api/prefs'] = shape(pc.ask('PUT', '/api/prefs', {'audioLang': 'eng', 'subLang': 'nor', 'subs': 'auto'}))

    for r in ('/api/state', '/api/home', '/api/movies', '/api/shows', '/api/search?q=the', '/api/settings', '/api/update', '/api/prefs',
              '/api/diagnostics', '/api/connect', '/api/libraries'):
        answers['GET ' + r] = shape(phone.ask('GET', r))
    show = query("SELECT id FROM items WHERE kind='show' AND title='Good Show'")[0][0]
    answers['GET /api/shows/{id}'] = shape(phone.ask('GET', '/api/shows/' + show))
    answers['POST /api/libraries/scan'] = shape(other.ask('POST', '/api/libraries/scan'))
    for what, path in (('sent as it is', 'Filmer/The Long Winter (1998).mp4'), ('repackaged', '4K/Night Train (2020).mkv')):
        answers['POST /api/items/{id}/play, ' + what] = shape(phone.ask('POST', f'/api/items/{item(path)[0]}/play', {}))
finally:
    program.send_signal(signal.SIGTERM)
    program.wait(30)

marks = {path: [place, length, watched] for path, place, length, watched in query(
    'SELECT f.rel_path, p.position_ms, p.duration_ms, p.played FROM progress p JOIN versions v ON v.item_id=p.item_id JOIN files f ON f.version_id=v.id')}
assert len(marks) == 12, marks
packed = os.path.join(WORK, VERSION + '.db')
shutil.copyfile(os.path.join(DATA, 'localmedia.db'), packed)
c = sqlite3.connect(packed)
c.execute("UPDATE libraries SET path='LIBRARY'")
c.execute("DELETE FROM sqlite_stat4 WHERE tbl='libraries'")  # samples of the table, the path among them
c.commit()
c.execute('VACUUM')
c.execute('PRAGMA journal_mode=DELETE')
c.close()
assert WORK.encode() not in open(packed, 'rb').read(), 'the folder of this PC is still in it'
with open(packed, 'rb') as f, open(os.path.join(HERE, VERSION + '.db.gz'), 'wb') as out:
    out.write(gzip.compress(f.read(), 9, mtime=0))
with open(os.path.join(HERE, VERSION + '.json'), 'w') as out:
    json.dump({'signIns': [c.value for d in (pc, phone, other) for c in d.jar], 'marks': marks, 'answers': answers}, out, indent=1, sort_keys=True)
    out.write('\n')
print(VERSION, len(marks), 'files watched,', len(answers), 'kinds of answer')
