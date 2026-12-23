"""One evening on that home network. argv: which build of the program, then options for pcside."""
import sys, os, time, subprocess, shutil, json, urllib.request
sys.path.insert(0, '/tmp/claude-0/s/468649698126/scratchpad/casting-own-side/scripts')
import lan; W = lan.W
build, more = sys.argv[1], sys.argv[2:]
ns = lan.build()
try:
    lan.run(ns['tv'], [W+'/bin/faketv', '-ip', '192.168.77.50', '-name', 'Living room TV'], 'tv.jsonl')
    lan.run(ns['stick'], [W+'/bin/fakecast', '-ip', '192.168.77.51', '-name', 'Bedroom stick'], 'stick.jsonl')
    bad = [('66', ['-location', 'http://127.0.0.1:18392/health']), ('67', ['-redirect', 'http://127.0.0.1:18392/health']),
           ('68', ['-control', 'http://10.66.0.1/admin']), ('69', ['-location', 'http://192.168.77.50:49152/desc.xml'])]
    for n, how in bad:
        lan.run(ns['bad'], [W+'/bin/faketv', '-ip', '192.168.77.'+n, '-name', 'Bad '+n, '-udn', 'uuid:bad-'+n] + how, 'bad%s.jsonl' % n)
    data = W+'/data-'+build+'-'+str(os.getpid()); os.makedirs(data)
    lan.run(None, [W+'/bin/'+build, '-data', data, '-port', '18392', '-no-browser', '-no-tray', '-no-update'], 'server.log')
    time.sleep(2)
    lan.run(None, [W+'/bin/pcside', '-folder', W+'/films/Films'] + more, 'pcside.log').wait(170)
    print(open(W+'/logs/pcside.log').read())
finally:
    lan.end()
