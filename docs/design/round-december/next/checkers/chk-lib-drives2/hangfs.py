# A drive that never answers: a FUSE mount whose other end accepts the
# mount and then says nothing. Usage: hangfs.py <mountpoint> <pidfile>
# It is laid over a folder; SIGTERM ends it (umount -l is done by the caller).
import os, sys, struct, ctypes, signal, time
mp, pidf = sys.argv[1], sys.argv[2]
libc = ctypes.CDLL(None, use_errno=True)
fd = os.open("/dev/fuse", os.O_RDWR)
opts = "fd=%d,rootmode=40000,user_id=0,group_id=0,allow_other" % fd
if libc.mount(b"hangfs", mp.encode(), b"fuse", 0, opts.encode()) != 0:
    print("mount failed", os.strerror(ctypes.get_errno())); sys.exit(1)
buf = os.read(fd, 1 << 17)                 # FUSE_INIT
ln, op, uniq = struct.unpack("<IIQ", buf[:16])
major, minor, ra, flags = struct.unpack("<IIII", buf[40:56])
body = struct.pack("<IIIIHHIIHHI28s", 7, min(minor, 31), ra, 0, 12, 9, 4096, 1, 0, 0, 0, b"")[:64]
body = body.ljust(64, b"\0")
os.write(fd, struct.pack("<IiQ", 16 + len(body), 0, uniq) + body)
open(pidf, "w").write(str(os.getpid()))
print("hanging at", mp, flush=True)
if len(sys.argv) > 3:                      # do not even take them: whoever waits can still be ended
    while True: time.sleep(3600)
n = 0
while True:                                # take the questions, answer none
    try:
        b = os.read(fd, 1 << 17)
    except OSError as e:
        print("ended", e); break
    ln, op, uniq = struct.unpack("<IIQ", b[:16])
    n += 1
    print(time.strftime("%H:%M:%S"), "asked op", op, "nr", n, flush=True)
