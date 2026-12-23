"""Does a renderer answer a search sent to its own address, when the search to all is lost?"""
import sys, os, time, subprocess, socket
sys.path.insert(0, '/tmp/claude-0/s/468649698126/scratchpad/casting-own-side/scripts')
import lan; W = lan.W
R = W+'/gmr/root'; L = R+'/usr/lib/x86_64-linux-gnu'
env = {k: v for k, v in os.environ.items() if not k.lower().endswith('_proxy')}
env.update(LD_LIBRARY_PATH=L, GST_PLUGIN_SYSTEM_PATH_1_0=L+'/gstreamer-1.0', GST_REGISTRY_1_0=W+'/gmr/registry.bin', GIO_USE_PROXY_RESOLVER='dummy', GSETTINGS_SCHEMA_DIR=R+'/usr/share/glib-2.0/schemas')
ns = lan.build()
try:
    p = subprocess.Popen(['nsenter', '-t', str(ns['tv']), '-n', 'nice', '-n', '10', R+'/usr/bin/gmediarender', '-I', 'x-tv', '-p', '49494', '-u', '11111111-2222-3333-4444-555555555555', '-f', 'R', '-o', 'gst',
        '--gstout-videosink=fakesink sync=true', '--gstout-audiopipe=fakesink sync=true'], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    lan.procs.append(p); time.sleep(5)
    for what, to in (('to all', '239.255.255.250'), ('to the TV alone', '192.168.77.50')):
        s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.settimeout(4)
        s.setsockopt(socket.IPPROTO_IP, socket.IP_MULTICAST_IF, socket.inet_aton('192.168.77.10'))
        b = time.time(); s.sendto(('M-SEARCH * HTTP/1.1\r\nHOST: %s:1900\r\nMAN: "ssdp:discover"\r\nMX: 1\r\nST: urn:schemas-upnp-org:device:MediaRenderer:1\r\n\r\n' % to).encode(), (to, 1900))
        try:
            d, who = s.recvfrom(3000); print(what, '-> answer from', who[0], 'after %.1f s' % (time.time()-b), [l for l in d.decode().split('\r\n') if l.upper().startswith(('LOCATION', 'USN', 'SERVER'))])
        except socket.timeout: print(what, '-> no answer')
finally:
    lan.end()
