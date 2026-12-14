# Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
# Genera rsrc_windows_amd64.syso (icono + versión + manifiesto) sin herramientas externas.
import struct, sys
ICO, OUT, VER = sys.argv[1], sys.argv[2], sys.argv[3]
def u16(s): return (s+"\0").encode("utf-16-le")
def pad4(b): return b + b"\0"*(-len(b)%4)

# --- iconos
ico=open(ICO,"rb").read()
_,_,n=struct.unpack_from("<HHH",ico,0)
imgs=[]; grp=struct.pack("<HHH",0,1,n)
for i in range(n):
    w,h,c,r,pl,bc,size,off=struct.unpack_from("<BBBBHHII",ico,6+16*i)
    imgs.append(ico[off:off+size])
    grp+=struct.pack("<BBBBHHIH",w,h,c,r,pl,bc,size,i+1)

# --- versión
def node(key, value=b"", vlen=0, typ=0, children=()):
    body=struct.pack("<HHH",0,vlen,typ)+u16(key)
    body=pad4(body)+value
    body=pad4(body)
    for ch in children: body=pad4(body)+ch
    return struct.pack("<H",len(body))+body[2:]
a,b,c=[int(x) for x in VER.split(".")]
ms,ls=(a<<16)|b,(c<<16)
fixed=struct.pack("<13I",0xFEEF04BD,0x00010000,ms,ls,ms,ls,0x3F,0,0x40004,1,0,0,0)
strings=[("CompanyName","YOUNIVERSES"),("FileDescription","Portals"),("FileVersion",VER),("InternalName","Portals"),
 ("LegalCopyright","© 2026 YOUNIVERSES"),("OriginalFilename","Portals.exe"),("ProductName","Portals"),("ProductVersion",VER)]
st=[node(k,u16(v),len(v)+1,1) for k,v in strings]
version=node("VS_VERSION_INFO",fixed,len(fixed),0,[
  node("StringFileInfo",typ=1,children=[node("040904B0",typ=1,children=st)]),
  node("VarFileInfo",typ=1,children=[node("Translation",struct.pack("<HH",0x0409,0x04B0),4,0)])])
manifest=b'''<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="YOUNIVERSES.Portals" version="%s.0"/>
  <description>Portals</description>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo>
  <application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings>
    <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
    <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
  </windowsSettings></application>
  <dependency><dependentAssembly><assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/></dependentAssembly></dependency>
</assembly>''' % VER.encode()

# tipos -> {id: datos}
res={3:{i+1:d for i,d in enumerate(imgs)},14:{1:grp},16:{1:version},24:{1:manifest}}
LANG=0x0409
# --- disposición: directorios, luego entradas de datos, luego datos
def dirsize(k): return 16+8*k
types=sorted(res)
off=dirsize(len(types))
name_dirs={}
for t in types:
    name_dirs[t]=off; off+=dirsize(len(res[t]))
lang_dirs={}
for t in types:
    for i in sorted(res[t]):
        lang_dirs[(t,i)]=off; off+=dirsize(1)
data_entries={}
for t in types:
    for i in sorted(res[t]):
        data_entries[(t,i)]=off; off+=16
blobs={}
for t in types:
    for i in sorted(res[t]):
        off+=(-off)%8; blobs[(t,i)]=off; off+=len(res[t][i])
buf=bytearray(off); relocs=[]
def put_dir(at, entries):
    struct.pack_into("<IIHHHH",buf,at,0,0,0,0,0,len(entries))
    for k,(ident,target,sub) in enumerate(entries):
        struct.pack_into("<II",buf,at+16+8*k,ident,target|(0x80000000 if sub else 0))
put_dir(0,[(t,name_dirs[t],True) for t in types])
for t in types:
    put_dir(name_dirs[t],[(i,lang_dirs[(t,i)],True) for i in sorted(res[t])])
    for i in sorted(res[t]):
        put_dir(lang_dirs[(t,i)],[(LANG,data_entries[(t,i)],False)])
        de=data_entries[(t,i)]
        struct.pack_into("<IIII",buf,de,blobs[(t,i)],len(res[t][i]),0,0)
        relocs.append(de)
        buf[blobs[(t,i)]:blobs[(t,i)]+len(res[t][i])]=res[t][i]
raw=bytes(buf)
# --- COFF
ptr_raw=20+40; ptr_rel=ptr_raw+len(raw); ptr_sym=ptr_rel+10*len(relocs)
out=struct.pack("<HHIIIHH",0x8664,1,0,ptr_sym,1,0,0)
out+=struct.pack("<8sIIIIIIHHI",b".rsrc",0,0,len(raw),ptr_raw,ptr_rel,0,len(relocs),0,0x40000040)
out+=raw
for r in relocs: out+=struct.pack("<IIH",r,0,3)
out+=struct.pack("<8sIhHBB",b".rsrc",0,1,0,3,0)
out+=struct.pack("<I",4)
open(OUT,"wb").write(out)
print("syso", len(out), "bytes,", len(imgs), "iconos")
