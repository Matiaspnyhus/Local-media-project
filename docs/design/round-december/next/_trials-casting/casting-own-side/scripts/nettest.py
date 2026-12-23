import sys
sys.path.insert(0, '/tmp/claude-0/s/468649698126/scratchpad/casting-own-side/pylib')
from pyroute2 import IPRoute
ip = IPRoute()
for kind, kw in (('dummy', {}), ('veth', {'peer': 'vp0'}), ('bridge', {})):
    try:
        ip.link('add', ifname='t' + kind[:5], kind=kind, **kw)
        print(kind, 'ok')
    except Exception as e:
        print(kind, 'no', e)
print([l.get_attr('IFLA_IFNAME') for l in ip.get_links()])
