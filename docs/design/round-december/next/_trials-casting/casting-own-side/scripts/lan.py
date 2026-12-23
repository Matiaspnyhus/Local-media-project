"""A home network of my own, run under `unshare -n`: nothing here touches the
machine's real network, and all of it is gone when this script ends.

  the PC      home 192.168.77.10/24, a VPN 10.66.0.5/24 that takes the
              default route, and a virtual adapter 172.25.0.1/20
  the switch  joins the home devices
  the TV      192.168.77.50   the stick 192.168.77.51
  bad ones    192.168.77.66 .67 .68 .69
"""
import json, os, signal, subprocess, sys, time
W='/tmp/claude-0/s/468649698126/scratchpad/casting-own-side'
sys.path.insert(0, W+'/pylib')
from pyroute2 import IPRoute

inside = '''
import sys; sys.path.insert(0, %r)
from pyroute2 import IPRoute
ip = IPRoute()
def up(n, *addrs):
    i = ip.link_lookup(ifname=n)[0]
    for a in addrs:
        h, p = a.split('/'); ip.addr('add', index=i, address=h, prefixlen=int(p))
    ip.link('set', index=i, state='up')
''' % (W+'/pylib')
procs = []
def hold():
    p = subprocess.Popen(['unshare', '-n', 'sleep', '1200']); procs.append(p); time.sleep(0.1); return p.pid
def at(pid, code):
    subprocess.run(['nsenter', '-t', str(pid), '-n', 'python3', '-c', inside + code], check=True)
def run(pid, args, log):
    f = open(W+'/logs/'+log, 'w')
    p = subprocess.Popen((['nsenter', '-t', str(pid), '-n'] if pid else []) + args, stdout=f, stderr=subprocess.STDOUT); procs.append(p); return p

def build():
    os.makedirs(W+'/logs', exist_ok=True)
    ip = IPRoute()
    ns = {n: hold() for n in ('switch', 'tv', 'stick', 'bad', 'vpn', 'virt')}
    # the adapters a Windows PC often has besides the home network come first
    ip.link('add', ifname='vpn0', kind='veth', peer={'ifname': 'peer', 'net_ns_pid': ns['vpn']})
    ip.link('add', ifname='virt0', kind='veth', peer={'ifname': 'peer', 'net_ns_pid': ns['virt']})
    ip.link('add', ifname='home0', kind='veth', peer={'ifname': 'p-pc', 'net_ns_pid': ns['switch']})
    for n in ('tv', 'stick', 'bad'):
        ip.link('add', ifname='x-'+n, kind='veth', peer={'ifname': 'p-'+n, 'net_ns_pid': ns['switch']})
        ip.link('set', index=ip.link_lookup(ifname='x-'+n)[0], net_ns_pid=ns[n])
    at(ns['switch'], '''
ip.link('add', ifname='br0', kind='bridge', br_mcast_snooping=0); br = ip.link_lookup(ifname='br0')[0]; up('br0')
for n in ('p-pc', 'p-tv', 'p-stick', 'p-bad'):
    ip.link('set', index=ip.link_lookup(ifname=n)[0], master=br); up(n)
''')
    at(ns['tv'], "up('lo'); up('x-tv', '192.168.77.50/24')")
    at(ns['stick'], "up('lo'); up('x-stick', '192.168.77.51/24')")
    at(ns['bad'], "up('lo'); up('x-bad', '192.168.77.66/24', '192.168.77.67/24', '192.168.77.68/24', '192.168.77.69/24')")
    at(ns['vpn'], "up('lo'); up('peer', '10.66.0.1/24')")
    at(ns['virt'], "up('lo'); up('peer', '172.25.0.2/20')")
    exec(inside + "up('lo'); up('vpn0', '10.66.0.5/24'); up('virt0', '172.25.0.1/20'); up('home0', '192.168.77.10/24'); ip.route('add', dst='default', gateway='10.66.0.1')", {})
    return ns

def end():
    for p in reversed(procs):
        try: p.terminate(); p.wait(8)
        except Exception: p.kill()
