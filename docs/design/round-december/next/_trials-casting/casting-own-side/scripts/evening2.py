"""Asks on that home network: what a plain search finds, which address the program would name first,
and what happens to a TV when its viewer signs out."""
import sys, os, time, json, socket, http.client
sys.path.insert(0, '/tmp/claude-0/s/468649698126/scratchpad/casting-own-side/scripts')
import lan; W = lan.W
ns = lan.build()
try:
    lan.run(ns['tv'], [W+'/bin/faketv', '-ip', '192.168.77.50', '-name', 'Living room TV'], 'tv.jsonl')
    data = W+'/data-e2-'+str(os.getpid()); os.makedirs(data)
    lan.run(None, [W+'/bin/localmedia-patched', '-data', data, '-port', '18392', '-no-browser', '-no-tray', '-no-update'], 'server.log')
    time.sleep(2)
    q = b'M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: "ssdp:discover"\r\nMX: 1\r\nST: ssdp:all\r\n\r\n'
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.settimeout(2.5); s.sendto(q, ('239.255.255.250', 1900))
    try: print('a plain search, leaving the way to the operating system, hears:', s.recvfrom(2000)[1])
    except socket.timeout: print('a plain search, leaving the way to the operating system, hears: nothing (it left by the VPN)')
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.settimeout(2.5); s.setsockopt(socket.IPPROTO_IP, socket.IP_MULTICAST_IF, socket.inet_aton('192.168.77.10')); s.sendto(q, ('239.255.255.250', 1900))
    print('the same search sent out by the home network hears:', s.recvfrom(2000)[1])
    print('---')
    lan.run(None, [W+'/bin/pcside', '-folder', W+'/films/Films', '-signout', 'Living'], 'pcside.log').wait(170)
    print(open(W+'/logs/pcside.log').read())
    # the address the page offers other devices today
    c = http.client.HTTPConnection('127.0.0.1', 18392, timeout=10)
    c.request('POST', '/api/login', json.dumps({'name': 'tester', 'password': 'a long test password'}), {'X-Requested-With': 'localmedia', 'Content-Type': 'application/json'})
    r = c.getresponse(); ck = r.getheader('Set-Cookie').split(';')[0]; r.read()
    c.request('GET', '/api/connect', headers={'Cookie': ck}); print('"Open on another device" offers, in this order:', c.getresponse().read().decode())
finally:
    lan.end()
