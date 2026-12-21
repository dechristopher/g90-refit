"""Tiny Thumb-2 xref disassembler. usage: re.py img xref ADDR|'str' ... | dis START [END] | func ADDR | callers ADDR"""
import sys,struct,re
from capstone import *

BASE=0x08004000
class Img:
    def __init__(s,p,code_end=None):
        s.b=open(p,'rb').read(); s.md=Cs(CS_ARCH_ARM,CS_MODE_THUMB|CS_MODE_MCLASS); s.md.detail=False
        s.end=code_end or len(s.b)
        s.ins={}; s.lit={}; s.calls={}
        s.sweep()
    def u32(s,a):
        o=a-BASE
        return struct.unpack_from('<I',s.b,o)[0] if 0<=o<=len(s.b)-4 else None
    def sweep(s):
        # find literal pool words while sweeping; skip them
        pool=set(); off=0x130 if True else 0
        a=BASE+off; pend={}
        b=s.b; end=min(s.end,len(b))
        while a-BASE<end-2:
            if a in pool: a+=4; continue
            n=0
            for (ad,sz,mn,op) in s.md.disasm_lite(b[a-BASE:a-BASE+4],a,1):
                n=sz; s.ins[ad]=(sz,mn,op)
                m=re.search(r'\[pc(?:, #(-?0x[0-9a-f]+|-?\d+))?\]',op)
                if m and mn.startswith(('ldr','vldr')):
                    t=((ad+4)&~3)+(int(m[1],0) if m[1] else 0); pool.add(t)
                    if mn.startswith('vldr') and op.startswith('d'): pool.add(t+4)
                    v=s.u32(t)
                    if v is not None: s.lit[ad]=(t,v)
                if mn in('bl','b.w','b') and op.startswith('#'): s.calls.setdefault(int(op[1:],0),[]).append((ad,mn))
            a+=n or 2
        s.pool=pool
        # movw/movt
        prev={}
        for ad in sorted(s.ins):
            sz,mn,op=s.ins[ad]
            if mn=='movw':
                r,i=op.split(', #'); prev[r]=(int(i,0),ad)
            elif mn=='movt':
                r,i=op.split(', #')
                if r in prev and ad-prev[r][1]<40: s.lit[ad]=(None,(int(i,0)<<16)|prev[r][0])
    def cstr(s,v):
        o=v-BASE
        if 0<=o<len(s.b):
            e=s.b.find(b'\0',o,o+40)
            if e>o:
                t=s.b[o:e]
                if all(32<=c<127 for c in t) and len(t)>=2: return t.decode()
    def fmt(s,a):
        sz,mn,op=s.ins[a]; x=''
        if a in s.lit:
            v=s.lit[a][1]; c=s.cstr(v); x=f'   ; ={v:#x}'+(f' {c!r}' if c else '')
            if mn.startswith('vldr'): x+=f' f={struct.unpack("<f",struct.pack("<I",v))[0]:.6g}'
        return f'{a:08x} {s.b[a-BASE:a-BASE+sz].hex():9}{mn:8}{op}{x}'
    def dis(s,a,e):
        while a<e:
            if a in s.ins: print(s.fmt(a)); a+=s.ins[a][0]
            elif a in s.pool: print(f'{a:08x} .word {s.u32(a):#x}'); a+=4
            else: a+=2
    def start(s,a):
        starts=sorted(k for k,v in s.calls.items() if any(m=='bl' for _,m in v))
        import bisect
        i=bisect.bisect_right(starts,a)-1; f=starts[i]
        x=a
        while x>f:
            if x in s.ins and s.ins[x][1] in('push','push.w','stmdb') and 'lr' in s.ins[x][2]: return x
            x-=2
        return f
    def xref(s,v): return [a for a,(t,x) in s.lit.items() if x==v]
def main():
    im=Img(sys.argv[1]); cmd=sys.argv[2]; A=sys.argv[3:]
    if cmd=='xref':
        for q in A:
            if re.fullmatch(r'0x[0-9a-f]+',q): vs=[int(q,0)]
            else: vs=[BASE+m.start()+1 for m in re.finditer(b'\0'+re.escape(q.encode())+b'\0',im.b)]
            for v in vs:
                print(q,hex(v),'code refs:',[f'{a:#x} in {im.start(a):#x}' for a in im.xref(v)],'data refs:',[hex(BASE+m.start()) for m in re.finditer(re.escape(struct.pack('<I',v)),im.b) if BASE+m.start() not in im.pool])
    elif cmd=='dis': im.dis(int(A[0],0),int(A[1],0))
    elif cmd=='callers':
        for q in A: print(q,[f'{a:#x}({m}) in {im.start(a):#x}' for a,m in im.calls.get(int(q,0),[])])
if __name__=='__main__': main()
