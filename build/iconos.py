# Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
from PIL import Image, ImageDraw
S=1024
def logo(t):
    k=4; s=t*k; f=s/120
    im=Image.new("RGBA",(s,s),(0,0,0,0)); d=ImageDraw.Draw(im)
    d.rounded_rectangle([0,0,s-1,s-1],radius=30*f,fill="#12162A")
    d.rounded_rectangle([20*f,24*f,56*f,96*f],radius=18*f,fill="#6C5CE7")
    d.rounded_rectangle([66*f,27*f,100*f,93*f],radius=17*f,outline="#22D3EE",width=round(6*f))
    d.rounded_rectangle([40*f,57*f,82*f,63*f],radius=3*f,fill="#ECEEF7")
    return im.resize((t,t),Image.LANCZOS)
logo(180).save("/home/claude/portals-repo/web/icono.png")
logo(512).save("/home/claude/portals-repo/build/icono-512.png")
big=logo(256)
big.save("/home/claude/portals-repo/build/portals.ico",sizes=[(16,16),(20,20),(24,24),(32,32),(40,40),(48,48),(64,64),(128,128),(256,256)])
logo(1024).save("/home/claude/portals-repo/build/portals.icns")
print("ok")
# ICO "clásico": BMP 32 bits para <=64 px, PNG para 128 y 256
import struct, io
sizes=[16,20,24,32,40,48,64,128,256]
entries=[]; datas=[]
for s in sizes:
    im=logo(s).convert("RGBA")
    if s<=64:
        px=im.tobytes("raw","BGRA")
        rows=[px[y*s*4:(y+1)*s*4] for y in range(s)][::-1]
        mask_row=((s+31)//32)*4
        dib=struct.pack("<IiiHHIIiiII",40,s,s*2,1,32,0,0,0,0,0,0)+b"".join(rows)+b"\0"*mask_row*s
    else:
        b=io.BytesIO(); im.save(b,"PNG"); dib=b.getvalue()
    datas.append(dib); entries.append(s)
off=6+16*len(sizes); out=struct.pack("<HHH",0,1,len(sizes)); body=b""
for s,d in zip(entries,datas):
    out+=struct.pack("<BBBBHHII",s%256,s%256,0,0,1,32,len(d),off+len(body)); body+=d
open("/home/claude/portals-repo/build/portals.ico","wb").write(out+body)
print("ico clásico ok")
# Iconos para instalar en el móvil (manifest): normal 192/512 y "maskable" con margen de seguridad
def maskable(t):
    k=4; s=t*k
    im=Image.new("RGBA",(s,s),"#12162A")
    inner=logo(int(t*0.78)).resize((int(s*0.78),int(s*0.78)),Image.LANCZOS)
    im.alpha_composite(inner,((s-inner.width)//2,(s-inner.height)//2))
    return im.resize((t,t),Image.LANCZOS)
logo(192).save("/home/claude/portals-repo/web/icono-192.png")
logo(512).save("/home/claude/portals-repo/web/icono-512.png")
maskable(512).save("/home/claude/portals-repo/web/icono-maskable.png")
print("iconos app ok")
