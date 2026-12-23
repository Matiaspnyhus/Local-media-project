# A small stand-in for a Cast TV, for checking a sender byte by byte. Messages are
# parsed by the protobuf code pychromecast generated from Google's definition, so a
# sender that forgets a required field is refused here as it would be there.
import argparse, json, select, socket, ssl, struct, sys, threading, time, uuid
a = argparse.ArgumentParser()
a.add_argument('--site'); a.add_argument('--cert'); a.add_argument('--key'); a.add_argument('--port', type=int, default=28009)
a.add_argument('--ip'); a.add_argument('--name', default='Living Room TV'); a.add_argument('--takeover', type=float); a.add_argument('--freeze', type=float)
a.add_argument('--refuse-type', default=''); a.add_argument('--finish', type=float); a.add_argument('--seconds', type=float, default=60)
o = a.parse_args(); sys.path.insert(0, o.site)
from pychromecast.generated.cast_channel_pb2 import CastMessage
from zeroconf import Zeroconf, ServiceInfo
T0 = time.time()
def say(*x): print(f'{time.time()-T0:6.2f}', *x, flush=True)
CONN, BEAT = 'urn:x-cast:com.google.cast.tp.connection', 'urn:x-cast:com.google.cast.tp.heartbeat'
RECV, MEDIA = 'urn:x-cast:com.google.cast.receiver', 'urn:x-cast:com.google.cast.media'
class TV:
    def __init__(s): s.app = None; s.vol = {'level': .5, 'muted': False, 'controlType': 'attenuation', 'stepInterval': .05}; s.media = None; s.msid = 0; s.clients = []; s.lock = threading.RLock()
    def rstatus(s):
        r = {'volume': s.vol, 'isActiveInput': True, 'isStandBy': False}
        if s.app: r['applications'] = [s.app]
        return r
    def pos(s):
        m = s.media
        if m and m['playerState'] == 'PLAYING': m['currentTime'] = m['_c'] + (time.time() - m['_t'])
        return m
    def mstatus(s, full=False):
        m = s.pos()
        if not m: return []
        d = {k: v for k, v in m.items() if not k.startswith('_') and (full or k != 'media')}
        return [d]
tv = TV()
class Client(threading.Thread):
    def __init__(s, c, who): super().__init__(daemon=True); s.c = c; s.who = who; s.virt = set(); s.sender = None; s.frozen = False; s.wl = threading.Lock()
    def send(s, src, dst, ns, obj):
        if s.frozen: return
        m = CastMessage(); m.protocol_version = 0; m.source_id = src; m.destination_id = dst; m.namespace = ns; m.payload_type = 0; m.payload_utf8 = json.dumps(obj)
        b = m.SerializeToString()
        with s.wl:
            try: s.c.sendall(struct.pack('>I', len(b)) + b)
            except OSError: pass
    def exact(s, n):
        b = b''
        while len(b) < n:
            d = s.c.recv(n - len(b))
            if not d: raise EOFError
            b += d
        return b
    def run(s):
        try:
            while True:
                n = struct.unpack('>I', s.exact(4))[0]
                if n > 65536: say('REFUSED: frame of', n, 'bytes'); break
                raw = s.exact(n); m = CastMessage(); m.ParseFromString(raw)
                if not m.IsInitialized(): say('REFUSED: required fields missing:', m.FindInitializationErrors()); break
                if s.frozen: continue
                s.handle(m, raw)
        except (EOFError, OSError, ssl.SSLError) as e: say('connection ended', type(e).__name__)
        except Exception as e: say('REFUSED:', type(e).__name__, e)
        with tv.lock:
            if s in tv.clients: tv.clients.remove(s)
        try: s.c.close()
        except OSError: pass
    def all(s, src, ns, obj):
        for c in list(tv.clients): c.send(src, '*' if c is not s else c.sender or '*', ns, obj)
    def handle(s, m, raw):
        ns, dst, src = m.namespace, m.destination_id, m.source_id; s.sender = src
        p = json.loads(m.payload_utf8) if m.payload_type == 0 else {}
        t, rid = p.get('type'), p.get('requestId', 0)
        if ns == BEAT:
            if t == 'PING': s.send(dst, src, BEAT, {'type': 'PONG'})
            return
        say(f'<- {src} > {dst} [{ns.split(".")[-1]}] {json.dumps(p)[:700]}')
        if ns == CONN:
            (s.virt.add if t == 'CONNECT' else s.virt.discard)(dst); return
        if dst not in s.virt: say('   ignored: no CONNECT to', dst, 'was sent first'); return
        if ns == RECV:
            if t == 'LAUNCH':
                time.sleep(.4)
                with tv.lock:
                    sid = str(uuid.uuid4()); tv.media = None
                    tv.app = {'appId': p['appId'], 'displayName': 'Default Media Receiver', 'isIdleScreen': False, 'launchedFromCloud': False, 'namespaces': [{'name': RECV}, {'name': MEDIA}], 'sessionId': sid, 'statusText': 'Default Media Receiver', 'transportId': sid, 'universalAppId': p['appId']}
            elif t == 'STOP':
                if tv.app and p.get('sessionId') == tv.app['sessionId']:
                    old = tv.app['transportId']; tv.app = None; tv.media = None; s.all(old, CONN, {'type': 'CLOSE'})
                else: s.send(dst, src, ns, {'type': 'INVALID_REQUEST', 'requestId': rid, 'reason': 'INVALID_SESSION'}); return
            elif t == 'SET_VOLUME': tv.vol.update({k: v for k, v in p['volume'].items() if k in ('level', 'muted')})
            elif t == 'GET_APP_AVAILABILITY': s.send(dst, src, ns, {'requestId': rid, 'responseType': t, 'availability': {x: 'APP_AVAILABLE' for x in p['appId']}}); return
            s.send(dst, src, ns, {'type': 'RECEIVER_STATUS', 'requestId': rid, 'status': tv.rstatus()})
            for c in list(tv.clients):
                if c is not s and t != 'GET_STATUS': c.send(dst, '*', ns, {'type': 'RECEIVER_STATUS', 'requestId': 0, 'status': tv.rstatus()})
        elif ns == MEDIA:
            if t == 'LOAD':
                if o.refuse_type and o.refuse_type in p['media'].get('contentType', ''):
                    s.send(dst, src, ns, {'type': 'LOAD_FAILED', 'requestId': rid, 'detailedErrorCode': 104, 'itemId': 1}); return
                if tv.media: tv.media.update(playerState='IDLE', idleReason='INTERRUPTED'); s.send(dst, src, ns, {'type': 'MEDIA_STATUS', 'requestId': 0, 'status': tv.mstatus()})
                tv.msid += 1; c = float(p.get('currentTime') or 0)
                md = dict(p['media']); md.setdefault('duration', 60)
                tv.media = {'mediaSessionId': tv.msid, 'playbackRate': 1, 'playerState': 'BUFFERING', 'currentTime': c, 'supportedMediaCommands': 12303, 'volume': {'level': 1, 'muted': False}, 'media': md, 'activeTrackIds': p.get('activeTrackIds', []), 'currentItemId': 1, 'repeatMode': 'REPEAT_OFF', '_c': c, '_t': time.time()}
                s.send(dst, src, ns, {'type': 'MEDIA_STATUS', 'requestId': rid, 'status': tv.mstatus(True)})
                time.sleep(.3); tv.media.update(playerState='PLAYING' if p.get('autoplay', True) else 'PAUSED', _t=time.time()); s.send(dst, src, ns, {'type': 'MEDIA_STATUS', 'requestId': 0, 'status': tv.mstatus()})
                me = tv.msid
                def later(sec, f): threading.Timer(sec, lambda: tv.msid == me and tv.media and f()).start()
                if o.takeover: later(o.takeover, lambda: s.taken(dst))
                if o.freeze: later(o.freeze, s.freeze)
                if o.finish: later(o.finish, lambda: s.done(dst))
                return
            if t == 'GET_STATUS': s.send(dst, src, ns, {'type': 'MEDIA_STATUS', 'requestId': rid, 'status': tv.mstatus(True)}); return
            if not tv.media or p.get('mediaSessionId') != tv.media['mediaSessionId']: s.send(dst, src, ns, {'type': 'INVALID_REQUEST', 'requestId': rid, 'reason': 'INVALID_MEDIA_SESSION_ID'}); return
            x = tv.pos()
            if t == 'PAUSE': x.update(playerState='PAUSED')
            elif t == 'PLAY': x.update(playerState='PLAYING', _c=x['currentTime'], _t=time.time())
            elif t == 'SEEK':
                st = {'PLAYBACK_START': 'PLAYING', 'PLAYBACK_PAUSE': 'PAUSED'}.get(p.get('resumeState'), x['playerState']); x.update(currentTime=p['currentTime'], _c=p['currentTime'], _t=time.time(), playerState=st)
            elif t == 'EDIT_TRACKS_INFO': x.update(activeTrackIds=p.get('activeTrackIds', []))
            elif t == 'STOP': x.update(playerState='IDLE', idleReason='CANCELLED')
            else: s.send(dst, src, ns, {'type': 'INVALID_REQUEST', 'requestId': rid, 'reason': 'INVALID_COMMAND'}); return
            s.send(dst, src, ns, {'type': 'MEDIA_STATUS', 'requestId': rid, 'status': tv.mstatus()})
        else: s.send(dst, src, ns, {'type': 'INVALID_REQUEST', 'requestId': rid})
    def taken(s, tr):
        say('** somebody else starts another app'); tv.media.update(playerState='IDLE', idleReason='INTERRUPTED'); s.all(tr, MEDIA, {'type': 'MEDIA_STATUS', 'requestId': 0, 'status': tv.mstatus()})
        s.all(tr, CONN, {'type': 'CLOSE'}); tv.media = None; tv.app = {'appId': '233637DE', 'displayName': 'YouTube', 'isIdleScreen': False, 'namespaces': [], 'sessionId': 'other', 'transportId': 'other', 'statusText': 'YouTube'}
        s.all('receiver-0', RECV, {'type': 'RECEIVER_STATUS', 'requestId': 0, 'status': tv.rstatus()})
    def freeze(s): say('** the TV goes silent (switched off at the wall)'); s.frozen = True
    def done(s, tr): say('** the film ends'); tv.media.update(playerState='IDLE', idleReason='FINISHED'); s.all(tr, MEDIA, {'type': 'MEDIA_STATUS', 'requestId': 0, 'status': tv.mstatus()})
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); ctx.load_cert_chain(o.cert, o.key)
srv = socket.create_server((o.ip, o.port)); ident = uuid.uuid4().hex
zc = Zeroconf(interfaces=[o.ip]); txt = {'id': ident, 'cd': '0' * 32, 'rm': '', 've': '05', 'md': 'Chromecast', 'ic': '/setup/icon.png', 'fn': o.name, 'ca': '463365', 'st': '0', 'bs': 'FA8FCA000000', 'nf': '1', 'rs': ''}
info = ServiceInfo('_googlecast._tcp.local.', f'Chromecast-{ident}._googlecast._tcp.local.', port=o.port, addresses=[socket.inet_aton(o.ip)], properties=txt, server=f'{ident[:8]}-stand-in.local.')
zc.register_service(info, strict=False); say('ready on', o.ip, o.port)
srv.settimeout(.5); end = time.time() + o.seconds
def beat():
    while time.time() < end:
        time.sleep(5)
        for c in list(tv.clients): c.send('receiver-0', c.sender or 'sender-0', BEAT, {'type': 'PING'})
threading.Thread(target=beat, daemon=True).start()
while time.time() < end:
    try: c, who = srv.accept()
    except TimeoutError: continue
    try: c = ctx.wrap_socket(c, server_side=True)
    except (ssl.SSLError, OSError) as e: say('TLS refused', e); continue
    say('connection from', who[0], c.version()); k = Client(c, who); tv.clients.append(k); k.start()
zc.unregister_service(info); zc.close()
