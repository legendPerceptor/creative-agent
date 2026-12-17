"""Create a synthetic Bayer calibration fixture without a JPEG preview."""
import array
from pathlib import Path
import struct
import sys

def fixture(w=960,h=640):
    entries={}
    def tag(n,t,v):
        width={1:1,2:1,3:2,4:4,5:8,10:8}[t]
        if isinstance(v,int): v=[v]
        if isinstance(v,list): v=struct.pack("<"+{1:"B",3:"H",4:"I",5:"I",10:"i"}[t]*len(v),*v)
        entries[n]=(t,len(v)//width,v)
    tag(254,4,0);tag(256,4,w);tag(257,4,h);tag(258,3,16);tag(259,3,1)
    tag(262,3,32803);tag(271,2,b"Creative\0");tag(272,2,b"Test sensor\0")
    tag(273,4,0);tag(274,3,1);tag(277,3,1);tag(278,4,h);tag(279,4,w*h*2)
    tag(284,3,1);tag(33421,3,[2,2]);tag(33422,1,[0,1,1,2])
    tag(50706,1,[1,4,0,0]);tag(50707,1,[1,1,0,0]);tag(50708,2,b"Creative Test sensor\0")
    tag(50714,3,0);tag(50717,4,4095)
    tag(50721,10,[v for x in [10000,0,0,0,10000,0,0,0,10000] for v in (x,10000)])
    tag(50728,5,[1,1,1,1,1,1]);tag(50778,3,21)
    base=14+12*len(entries)
    tail=bytearray()
    offsets={}
    for n,(t,k,b) in sorted(entries.items()):
        if len(b)>4:
            offsets[n]=struct.pack("<I",base+len(tail));tail.extend(b)
            if len(tail)%2:tail.append(0)
    tag(273,4,base+len(tail))
    header=b"II*\0\x08\0\0\0"+struct.pack("<H",len(entries))
    for n,(t,k,b) in sorted(entries.items()):
        header+=struct.pack("<HHI",n,t,k)+offsets.get(n,b.ljust(4,b"\0"))
    samples=array.array("H",(180+int(2500*x/w)+((x//48+y//48)%2)*650 for y in range(h) for x in range(w)))
    if sys.byteorder!="little":samples.byteswap()
    return header+bytes(4)+tail+samples.tobytes()

if __name__=="__main__":
    with Path(sys.argv[1]).open("xb") as f:f.write(fixture())
