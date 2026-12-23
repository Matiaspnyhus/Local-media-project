import http.client, json, socket
def call(c, m, p, b=None, ck=None):
    h = {'X-Requested-With': 'localmedia', 'Content-Type': 'application/json'}
    if ck: h['Cookie'] = ck
    c.request(m, p, json.dumps(b) if b is not None else None, h); r = c.getresponse(); d = r.read(); return r, d
for name, port in (('as it is', 18391), ('with the changes', 18392)):
    c = http.client.HTTPConnection('127.0.0.1', port, timeout=20)
    r, _ = call(c, 'POST', '/api/login', {'name': 'tester', 'password': 'a long test password'}); ck = r.getheader('Set-Cookie').split(';')[0]
    call(c, 'POST', '/api/capabilities', {'hls': False, 'containers': {'mp4': True}, 'video': {'h264': True}, 'audio': {'aac': True}}, ck)
    items = json.loads(call(c, 'GET', '/api/movies', ck=ck)[1])['items']; i = [x for x in items if x['title'] == 'Direct Film'][0]['id']
    u = json.loads(call(c, 'POST', '/api/items/%s/play' % i, {}, ck)[1])['url']
    print(name)
    for what, req in (('HTTP/1.0, no Host line', 'GET %s HTTP/1.0\r\nRange: bytes=0-99\r\n\r\n' % u),
                      ('HTTP/1.0 with Host', 'GET %s HTTP/1.0\r\nHost: 127.0.0.1:%d\r\nRange: bytes=0-99\r\n\r\n' % (u, port)),
                      ('HTTP/1.1, asks by time (DLNA)', 'GET %s HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nTimeSeekRange.dlna.org: npt=60.000-\r\nConnection: close\r\n\r\n' % (u, port)),
                      ('HTTP/1.1, whole address in the first line', 'GET http://127.0.0.1:%d%s HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nRange: bytes=0-99\r\nConnection: close\r\n\r\n' % (port, u, port)),
                      ('& written as &amp; in the address', 'GET %s HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nRange: bytes=0-99\r\nConnection: close\r\n\r\n' % (u.replace('&', '&amp;'), port)),
                      ('& written as %26 in the address', 'GET %s HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nRange: bytes=0-99\r\nConnection: close\r\n\r\n' % (u.replace('&', '%26'), port))):
        s = socket.create_connection(('127.0.0.1', port)); s.settimeout(5); s.sendall(req.encode()); print('  %-45s %s' % (what, s.recv(400).split(b'\r\n')[0].decode())); s.close()
