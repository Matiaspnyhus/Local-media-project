# sheet.py out.png height file...   puts pictures beside each other at one height
import sys
from PIL import Image
out,h=sys.argv[1],int(sys.argv[2])
ims=[Image.open(f).convert('RGB') for f in sys.argv[3:]]
ims=[i.resize((round(i.width*h/i.height),h),Image.LANCZOS) if i.height!=h else i for i in ims]
W=sum(i.width for i in ims)+12*(len(ims)-1)
s=Image.new('RGB',(W,h),(255,0,255))
x=0
for i in ims:
    s.paste(i,(x,0)); x+=i.width+12
s.save(out); print(s.size)
