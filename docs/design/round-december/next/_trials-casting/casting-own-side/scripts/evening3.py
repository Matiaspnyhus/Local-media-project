"""The same evening with a renderer that somebody else wrote (gmediarender, on GStreamer) in place of my stand-in TV."""
import sys, os, time, subprocess
sys.path.insert(0, '/tmp/claude-0/s/468649698126/scratchpad/casting-own-side/scripts')
import lan; W = lan.W
build = sys.argv[1]
R = W+'/gmr/root'; L = R+'/usr/lib/x86_64-linux-gnu'
env = {k: v for k, v in os.environ.items() if not k.lower().endswith('_proxy')}
env.update(LD_LIBRARY_PATH=L, GST_PLUGIN_SYSTEM_PATH_1_0=L+'/gstreamer-1.0', GST_PLUGIN_SCANNER_1_0=L+'/gstreamer1.0/gstreamer-1.0/gst-plugin-scanner',
           GST_REGISTRY_1_0=W+'/gmr/registry.bin', GIO_USE_PROXY_RESOLVER='dummy', GSETTINGS_SCHEMA_DIR=R+'/usr/share/glib-2.0/schemas')
ns = lan.build()
try:
    f = open(W+'/logs/gmr.err', 'w')
    p = subprocess.Popen(['nsenter', '-t', str(ns['tv']), '-n', 'nice', '-n', '10', R+'/usr/bin/gmediarender', '-I', 'x-tv', '-p', '49494', '-u', '11111111-2222-3333-4444-555555555555',
        '-f', 'Somebody elses renderer', '-o', 'gst', '--gstout-videosink=fakesink sync=true', '--gstout-audiopipe=fakesink sync=true', '--logfile', W+'/logs/gmr.log'], env=env, stdout=subprocess.DEVNULL, stderr=f)
    lan.procs.append(p)
    data = W+'/data-g-'+build+'-'+str(os.getpid()); os.makedirs(data)
    lan.run(None, [W+'/bin/'+build, '-data', data, '-port', '18392', '-no-browser', '-no-tray', '-no-update'], 'server.log')
    lan.run(None, [W+'/bin/relay'], 'relay.log')
    time.sleep(6)
    lan.run(None, [W+'/bin/pcside', '-folder', W+'/films/Films', '-port', '18394', '-longer'] + sys.argv[2:], 'pcside.log').wait(150)
    print(open(W+'/logs/pcside.log').read()); print('--- what the renderer asked the program for'); print(open(W+'/logs/relay.log').read())
finally:
    lan.end()
