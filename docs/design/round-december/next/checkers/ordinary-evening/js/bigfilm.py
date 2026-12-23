# makes a large film that takes up little room on the disk: each picture gets a piece of filler (NAL type 12) that is a hole in the file
import struct, sys, subprocess, os
src, dst, per = sys.argv[1], sys.argv[2], int(sys.argv[3])
b = open(src,'rb').read()
def boxes(s,e):
    p=s
    while p+8<=e:
        n,=struct.unpack('>I',b[p:p+4]); t=b[p+4:p+8]; h=8
        if n==1: n,=struct.unpack('>Q',b[p+8:p+16]); h=16
        yield t,p,p+h,p+n; p+=n
def find(s,e,t):
    return next(x for x in boxes(s,e) if x[0]==t)
moov=find(0,len(b),b'moov'); ftyp=find(0,len(b),b'ftyp')
tr=[]
for x in boxes(moov[2],moov[3]):
    if x[0]!=b'trak': continue
    mdia=find(x[2],x[3],b'mdia'); hd=find(mdia[2],mdia[3],b'hdlr'); kind=b[hd[2]+8:hd[2]+12]; minf=find(mdia[2],mdia[3],b'minf'); stbl=find(minf[2],minf[3],b'stbl')
    md=find(mdia[2],mdia[3],b'mdhd'); v=b[md[2]]; scale,=struct.unpack('>I',b[md[2]+(20 if v else 12):md[2]+(24 if v else 16)])
    sz=find(stbl[2],stbl[3],b'stsz'); fixed,n=struct.unpack('>II',b[sz[2]+4:sz[2]+12]); sizes=[fixed]*n if fixed else list(struct.unpack('>%dI'%n,b[sz[2]+12:sz[2]+12+4*n]))
    try: co=find(stbl[2],stbl[3],b'stco'); m,=struct.unpack('>I',b[co[2]+4:co[2]+8]); offs=list(struct.unpack('>%dI'%m,b[co[2]+8:co[2]+8+4*m]))
    except StopIteration: co=find(stbl[2],stbl[3],b'co64'); m,=struct.unpack('>I',b[co[2]+4:co[2]+8]); offs=list(struct.unpack('>%dQ'%m,b[co[2]+8:co[2]+8+8*m]))
    sc=find(stbl[2],stbl[3],b'stsc'); k,=struct.unpack('>I',b[sc[2]+4:sc[2]+8]); ent=[struct.unpack('>III',b[sc[2]+8+12*i:sc[2]+20+12*i]) for i in range(k)]
    so=[]; j=0; i=0
    for c in range(1,m+1):
        while j+1<k and ent[j+1][0]<=c: j+=1
        p=offs[c-1]
        for _ in range(ent[j][1]):
            if i<n: so.append(p); p+=sizes[i]; i+=1
    st=find(stbl[2],stbl[3],b'stts'); q,=struct.unpack('>I',b[st[2]+4:st[2]+8]); times=[]; t=0
    for i in range(q):
        c,d=struct.unpack('>II',b[st[2]+8+8*i:st[2]+16+8*i])
        for _ in range(c): times.append(t/scale); t+=d
    tr.append(dict(kind=kind,sizes=sizes,so=so,times=times,trak=x,mdia=mdia,minf=minf,stbl=stbl))
f=open(dst,'wb'); f.write(b[ftyp[1]:ftyp[3]]); start=f.tell(); f.write(b'\0\0\0\1mdat'+b'\0'*8)
order=sorted(((t,ti,i) for ti,T in enumerate(tr) for i,t in enumerate(T['times'])))
for T in tr: T['ns']=[0]*len(T['sizes']); T['no']=[0]*len(T['sizes'])
for t,ti,i in order:
    T=tr[ti]; p=f.tell(); d=b[T['so'][i]:T['so'][i]+T['sizes'][i]]; f.write(d); n=len(d)
    if T['kind']==b'vide' and per: f.write(struct.pack('>IB',per+1,0x0C)); f.seek(per,1); n+=5+per
    T['no'][i]=p; T['ns'][i]=n
end=f.tell(); f.seek(start+8); f.write(struct.pack('>Q',end-start)); f.seek(end)
def rebuild(s,e,path,T):
    out=b''
    for t,p,h,q in boxes(s,e):
        if path and t==path[0]: body=rebuild(h,q,path[1:],T); out+=struct.pack('>I',len(body)+8)+t+body
        elif not path and t in (b'stsz',b'stco',b'co64',b'stsc'):
            n=len(T['ns'])
            if t==b'stsz': body=struct.pack('>III',0,0,n)+struct.pack('>%dI'%n,*T['ns'])
            elif t==b'stsc': body=struct.pack('>IIIII',0,1,1,1,1)
            else: t=b'co64'; body=struct.pack('>II',0,n)+struct.pack('>%dQ'%n,*T['no'])
            out+=struct.pack('>I',len(body)+8)+t+body
        else: out+=b[p:q]
    return out
mv=b''; k=0
for t,p,h,q in boxes(moov[2],moov[3]):
    if t==b'trak': body=rebuild(h,q,[b'mdia',b'minf',b'stbl'],tr[k]); k+=1; mv+=struct.pack('>I',len(body)+8)+t+body
    else: mv+=b[p:q]
f.write(struct.pack('>I',len(mv)+8)+b'moov'+mv); f.close()
print(dst, os.path.getsize(dst)/1e9,'GB as a file,', os.stat(dst).st_blocks*512/1e6,'MB on the disk')
