"""Gera o ICO multirresolução e o objeto COFF de recursos para Go/Windows x64.
Uso: python gerar_icone.py (requer Pillow; não é necessário para recompilar com o .syso existente).
"""
from pathlib import Path
from PIL import Image
import struct

root = Path(__file__).resolve().parent
im = Image.open(root / 'logo.webp').convert('RGBA')
im.thumbnail((256, 256), Image.Resampling.LANCZOS)
canvas = Image.new('RGBA', (256, 256))
canvas.alpha_composite(im, ((256-im.width)//2, (256-im.height)//2))
canvas.save(root / 'logo.png')
sizes = (16, 24, 32, 48, 64, 128, 256)
# Ícones pequenos em DIB BGRA com máscara AND; 256 em PNG.
import io
icons = []
for s in sizes:
    pic = canvas.resize((s,s), Image.Resampling.LANCZOS)
    if s == 256:
        b=io.BytesIO(); pic.save(b,format='PNG'); payload=b.getvalue()
    else:
        rows=pic.transpose(Image.Transpose.FLIP_TOP_BOTTOM)
        mask_stride=((s+31)//32)*4
        mask=bytearray(mask_stride*s)
        for y in range(s):
            for x in range(s):
                if rows.getpixel((x,y))[3]==0: mask[y*mask_stride+x//8] |= 0x80>>(x%8)
        payload=struct.pack('<IiiHHIIiiII',40,s,2*s,1,32,0,s*s*4,0,0,0,0)+rows.tobytes('raw','BGRA')+mask
    icons.append((s,payload))
head=struct.pack('<HHH',0,1,len(icons)); offset=6+16*len(icons); entries=[]; groups=[]
for i,(s,payload) in enumerate(icons,1):
    prefix=struct.pack('<BBBBHHI',s%256,s%256,0,0,1,32,len(payload))
    entries.append(prefix+struct.pack('<I',offset));groups.append(prefix+struct.pack('<H',i));offset+=len(payload)
(root/'icone.ico').write_bytes(head+b''.join(entries)+b''.join(p for _,p in icons))
# PE resource tree: RT_ICON (3) and RT_GROUP_ICON (14), language 1046 (pt-BR).
resources={3:{i:p for i,(_,p) in enumerate(icons,1)},14:{1:head+b''.join(groups)}}
data=bytearray(); fixups=[]
def alloc(n):
    off=len(data);data.extend(b'\0'*n);return off
def put(off,fmt,*v):struct.pack_into(fmt,data,off,*v)
def tree(items,level=0):
    off=alloc(16+8*len(items));put(off+12,'<HH',0,len(items))
    for j,(key,val) in enumerate(sorted(items.items())):
        e=off+16+8*j
        if level<2:
            child=tree(val if level==0 else {1046:val},level+1);put(e,'<II',key,child|0x80000000)
        else:
            leaf=alloc(16);put(e,'<II',key,leaf);fixups.append((leaf,val))
    return off
tree(resources)
for off,payload in fixups:
    alloc((-len(data))%4);start=alloc(len(payload));data[start:start+len(payload)]=payload;put(off,'<IIII',start,len(payload),0,0)
alloc((-len(data))%4)
# AMD64 COFF, one .rsrc section. ADDR32NB relocations on resource data RVAs.
rawptr=60;relptr=rawptr+len(data);symptr=relptr+10*len(fixups)
coff=struct.pack('<HHIIIHH',0x8664,1,0,symptr,1,0,0)
section=struct.pack('<8sIIIIIIHHI',b'.rsrc',0,0,len(data),rawptr,relptr,0,len(fixups),0,0x40300040)
relocs=b''.join(struct.pack('<IIH',off,0,3) for off,_ in fixups)
symbol=struct.pack('<8sIhHBB',b'.rsrc',0,1,0,3,0)
(root/'icone_windows_amd64.syso').write_bytes(coff+section+data+relocs+symbol+struct.pack('<I',4))
