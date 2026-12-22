"""Integration test using a private sparse FAT32 test image and QEMU UART."""
import os, struct, zlib, subprocess, select, tempfile, time, pathlib, sys
from pathlib import Path
def words(*args):return struct.pack('<'+'I'*len(args),*args)
def unpack(buf):return struct.unpack('<'+'I'*(len(buf)//4),buf)
crc=zlib.crc32
key=Path('.local/update.key').read_bytes()
base,spc,res,fsize=2048,16,32,8192
first=base+res+2*fsize
app=Path('build/app.bin').read_bytes()
def makecard(path):
 with open(path,'wb') as f:
  def sector(n,data):
   f.seek(n*512);f.write(data)
  f.truncate(8<<30)
  b=bytearray(512);b[-2:]=b'\x55\xaa'
  b[450]=12;b[454:462]=words(base,(1<<24)-base)
  sector(0,b)
  b[11:17]=struct.pack('<HBHB',512,spc,res,2)
  b[32:40]=words((1<<24)-base,fsize);b[44:48]=words(2)
  sector(base,b)
  fat=[0xffffff8,0xfffffff,0xfffffff]
  root=bytearray(512)
  for x in (0,1):
   start=len(fat)
   fat.extend(list(range(start+1,start+64))+[0xfffffff])
   off=x*32
   root[off:off+11]=f'FMATRIX{x}BIN'.encode()
   root[off+11]=32
   root[off+26:off+32]=struct.pack('<HI',start,1<<19)
   loc=first+(start-2)*spc
   sector(loc,words(0x31534d46,x,0xceacb2b9,0)+key)
   if not x:
    header=words(0x31414d46,1,len(app),crc(app))
    sector(loc+1,header+words(crc(header)))
    sector(loc+2,app)
  sector(first,root)
  for i in range(2):sector(base+res+i*fsize,words(*fat))
def readexact(p,n):
 data=b''
 while len(data)<n:
  if not select.select([p.stdout],[],[],12)[0]:raise TimeoutError(data[-100:])
  r=p.stdout.read(n-len(data))
  if not r:raise EOFError(data)
  data+=r
 return data
def call(p,op,data=b'',err=0):
 packet=words(0x31584d46,op,len(data),crc(data))+data
 p.stdin.write(packet);p.stdin.flush()
 magic,error,n,check=unpack(readexact(p,16))
 assert (magic,error)==(0x31584d46,err),(hex(magic),error,n,check)
 body=readexact(p,n)
 assert crc(body)==check
 return body
def boot(img,gen,update,bios="build/fmatrix.img",expected=None):
 args=['qemu-system-arm','-M','raspi0','-display','none','-serial','stdio','-monitor','none','-nic','none','-bios',bios,'-drive',f'file={img},if=sd,format=raw']
 with subprocess.Popen(args,stdin=subprocess.PIPE,stdout=subprocess.PIPE,bufsize=0) as p:
  try:
   line=b''
   while not line.endswith(b'READY\r\n'):
    ch=readexact(p,1);line+=ch;sys.stdout.buffer.write(ch);sys.stdout.flush()
   status=unpack(call(p,1));print('status',status,flush=True)
   assert status[1]==1 and status[3]==gen,status
   if expected is not None:
    slot,payload=expected
    assert status[2:6]==(slot,gen,len(payload),crc(payload)),status
    if gen==2:
     data=words(0,2,2,2,1,0)+struct.pack('<8f',1,2,3,4,1,2,3,4)
     assert call(p,2,data)[16:]==struct.pack('<4f',7,10,15,22)
     print('verified previous application',flush=True)
     return
   testapp(p)
   if update:
    call(p,3,b'0'*16+app,5)
    assert unpack(call(p,4,key+app))==(gen,crc(app))
    payload=app+b'updated'
    assert unpack(call(p,3,key+payload))==(gen+1,crc(payload))
    testapp(p)
    print('update verified',flush=True)
  finally:p.terminate()
def check24(p):
 # Multiply a row by an identity, so every decoded bit reaches the output.
 # Vary both records' alignment, length and exponent independently.
 import random
 rng = random.Random(124901)
 for k in [1,2,3,4,5,7,8,15,16,31,62,63,64]:
  values=[-8388608,8388607,0,-1,1,-2,3,-129,128,65535]
  values=(values+[rng.randrange(-8388608,8388608) for _ in range(k)])[:k]
  def record(vals,e):
   return bytes([36,e])+b''.join(x.to_bytes(3,'little',signed=True) for x in vals)
  right=bytearray()
  for j in range(0,k,8):
   flat=[int(i==z) for i in range(k) for z in range(j,min(k,j+8))]
   for l in range(0,len(flat),64):right+=record(flat[l:l+64],127)
  for e in (1,126,231,232):
   # For exponent 232, -2^23 would overflow. Exercise the fallback.
   row=[x if e<=231 else x//2 for x in values]
   a=record(row,e)
   req=words(23,1,k,k,1,0,len(a))+a+right
   got=call(p,2,req)[16:]
   want=struct.pack('<%df'%k,*[x*2.0**(e-127) for x in row])
   assert got==want,(e,k,got[:8],want[:8])
  call(p,2,req[:-1],4)
  call(p,2,req[:29]+bytes([255])+req[30:],4)
  call(p,2,req[:29]+bytes([0])+req[30:],4)
  call(p,2,req[:24]+words(1)+req[28:],4)
 print('verified 24-bit signed decoding and truncated records',flush=True)
def testapp(p):
 version=unpack(call(p,2,words(0,1,1,1,1,0,0,0)))[3]
 if version>=41:
  from six_test import verify_six
  verify_six(call,p,version)
 if version>=38:
  from merge_test import verify_merge
  verify_merge(call,p,version)
 if version>=35:
  from slab_test import verify_slabs
  verify_slabs(call,p,version)
 if version>=34:
  from batch_test import verify_batch
  verify_batch(call,p,version)
 if version>=33:
  # An incomplete model frame must not reach a matrix or cache access.
  for n in (0,1,65):
   call(p,2,words(110,n,15,1,1,0,0x31574d46,0,*([91]*6),0,0),4)
  print("verified malformed W2 headers",flush=True)
 if version>=32:
  from projection_test import verify_projection
  verify_projection(call,p,version)
 if version>=29:
  from patch8_test import verify_patch8
  verify_patch8(call,p,version)
  from reuse_test import verify_panel_keep
  verify_panel_keep(call,p)
 if version>=28:
  from reuse_test import verify_keep
  verify_keep(call,p)
  from placement_test import verify_placement
  verify_placement(call,p)
 if version>=27:
  from patch16_test import verify_patch16
  verify_patch16(call,p)
 if version>=26:
  from quad_test import verify_panels
  verify_panels(call,p)
 if version>=25:
  from quad_test import verify_strips
  verify_strips(call,p)
 if version>=24:
  from quad_test import verify_quad
  verify_quad(call,p)
 if version>=23:
  from pair_test import verify_pairs
  verify_pairs(call,p,version)
 if version>=22:
  from sparse_test import verify_sparse
  verify_sparse(call,p)
 if version>=21:
  from affine_test import verify_affine
  verify_affine(call,p)
 if version>=20:
  from result_test import verify_result
  verify_result(call,p)
 if version>=19:
  from signs_test import verify_signs
  verify_signs(call,p)
 if version>=17:check24(p)
 for size,width in [(37,32),(145,8),(147,65)]:
  answers=[unpack(call(p,2,words(8,size,j,347,8,width))) for j in range(17 if version>=25 else 11 if version>=24 else 9 if version>=18 else 7)]
  assert len(set(v[2] for v in answers))==1,answers
  assert answers[2][4]==answers[3][4] and answers[1][4]==answers[5][4]
  assert answers[0][4]==answers[4][4]==answers[6][4]==size*size*4
  if version>=18:
   assert answers[7][4]<answers[3][4] and answers[8][4]<answers[5][4]
 if version>=18:
  # Two groups share an 8-column table. Odd m, a partial tile, and a
  # second batch. Each batch must address its own representative rows.
  m,k,n=3,3,11
  zero,one,two,minus=0,0x3f800000,0x40000000,0xbf800000
  b=words(*([one]*n+[two]*n+[minus]*n))
  batch=words(2,65537,one,65537,two,0x3f813f80,0xbf81bf80,0x40814000)
  tail=words(1,65537,one,0x3f803f80,0x0000bf80)
  book=batch+tail
  req=words(24,m,k,n,1,0)+b
  expected=struct.pack('<33f',*([4.]*n+[-6.]*n+[19.]*n))
  assert call(p,2,req+book)[16:]==expected
  body=words(25,m,k,n,1,0,len(book))+book
  right=(bytes([0])+words(one)+bytes([0])+words(two))*2+(bytes([0])+words(minus))*2
  assert call(p,2,body+right)[16:]==expected
  for bad in (book[:-4],book+words(0),words(0)+book[4:],words(17)+book[4:],words(2,129<<16|1)+book[8:]):
   call(p,2,req+bad,4)
  for code in (0,0x7f80,0x3f81,0x3fff):
   call(p,2,req+book[:20]+struct.pack('<H',code)+book[22:],4)
  call(p,2,body+right[:-1],4)
  print('verified 16-bit references, multiple tables, crossed indices and invalid scales',flush=True)
 # Reject truncated streams, an out-of-range row reference and an excessive group.
 for fields in [(1,1,0),(1,1,0,1),(2,1,0,0,0),(1,0,0,0)]:
  call(p,2,words(9,1,1,1,1,0,0,*fields),4)
 import random
 rng=random.Random(103)
 for m,k,n in [(2,2,2),(17,65,11),(31,129,32),(19,67,265)]:
  a=[rng.randrange(-5,6) for i in range(3*k)]
  b=[rng.randrange(-3,4) for i in range(k*n)]
  row=[a[i%3*k+j]*(-2 if i%2 else 1) for i in range(m) for j in range(k)]
  expect=[sum(row[i*k+l]*b[l*n+j] for l in range(k)) for i in range(m) for j in range(n)]
  fp=lambda a:struct.pack('<%df'%len(a),*a)
  def interleave(rows):
   out=bytearray()
   if len(rows)%2:rows.append([0]*k)
   for i in range(0,len(rows),2):
    for j in range(0,k,4):
     for r in rows[i:i+2]:out+=bytes(v&255 for v in r[j:j+4]).ljust(4,b'\0')
   return out
  data=interleave([row[i*k:i*k+k] for i in range(m)])+interleave([b[j::n] for j in range(n)])
  reply=call(p,2,words(7,m,k,n,1,0)+data)
  assert list(struct.unpack('<%df'%(m*n),reply[16:]))==expect
  if answers[0][3]>=16:
   assert call(p,2,words(21,m,k,n,2,0)+data)[16:]==reply[16:]
   call(p,2,words(21,m,k,n,1,0)+data[:-1],4)
  if answers[0][3]>=15:
   # Independent encoder: input exponents r,t,u followed by the same
   # signed bytes. The inner vector may vary arbitrarily and cancels.
   r=[i%31-14 for i in range(m)]
   u=[j%21-8 for j in range(n)]
   def axes(r,u):
    vec=r+[l%51-27 for l in range(k)]+u
    return words(15,m,k,n,1,0)+struct.pack('<%dh'%len(vec),*vec)+bytes(2*(len(vec)%2))+data
   req=axes(r,u)
   got=call(p,2,req)
   assert got[16:]==fp([x*2.**(r[i//n]-u[i%n]) for i,x in enumerate(expect)])
   if answers[0][3]>=16:
    assert call(p,2,words(22)+req[4:])[16:]==got[16:]
   for bad in [req[:-1],req+b'0',axes([200]*m,u),axes([-200]*m,u)]:
    call(p,2,bad,4)
   boundary=call(p,2,axes([0]*m,[126 if j%2 else -100 for j in range(n)]))
   assert boundary[16:]==fp([x*2.**(-126 if (i%n)%2 else 100) for i,x in enumerate(expect)])
  for mode in (0,1,2,3,5,9,10,13):
   left=fp(row) if mode not in (3,9) else words(k,3)+fp(a)+words(*[(0xc0000000 if i%2 else 0x3f800000)|(i%3) for i in range(m)])
   reply=call(p,2,words(mode,m,k,n,2,0)+fp(b)+left)
   assert list(struct.unpack("<%df"%(m*n),reply[16:]))==expect,(mode,m,k,n,reply[:32])
  # Make streams independently of Go. Rotate signed 8-, 16- and 24-bit
  # records with inverse unit scales. Include right strips over 256 columns.
  def record(x):
   data=bytearray()
   for r in range(0,len(x),64):
    size=1+(r//64)%3
    shift=(size-1)*8
    data+=bytes([33+size,127-shift])
    for v in x[r:r+64]:data+=(v<<shift).to_bytes(size,"little",signed=True)
   return data
  left,right=bytearray(),bytearray()
  for off in range(0,k,64):
   for i in range(0,m,16):
    left+=record([row[r*k+l] for r in range(i,min(m,i+16)) for l in range(off,min(k,off+64))])
   for j in range(0,n,8):
    right+=record([b[l*n+q] for l in range(off,min(k,off+64)) for q in range(j,min(n,j+8))])
  for mode in ([6,12,23] if version>=17 else [6,12]):
   stream=words(mode,m,k,n,1,0,len(left))+left+right
   reply=call(p,2,stream)
   assert list(struct.unpack("<%df"%(m*n),reply[16:]))==expect
   call(p,2,stream[:-1],4)
   call(p,2,stream[:29]+bytes([0])+stream[30:],4)
  # Add positive and negative changes to two rows, including a final column.
  desc=words(k,3)+fp(a)+words(*[(0xc0000000 if i%2 else 0x3f800000)|(i%3) for i in range(m)])
  # Combined operand format, one deep group with several column tiles.
  panel=bytearray()
  for j in range(0,n,8):
   for off in range(0,k,64):
    panel+=record([b[l*n+q] for l in range(off,min(k,off+64)) for q in range(j,min(n,j+8))])
  joint=words(14,m,k,n,1,0,len(desc))+desc+panel
  reply=call(p,2,joint)
  assert list(struct.unpack("<%df"%(m*n),reply[16:]))==expect
  call(p,2,joint[:-1],4)
  call(p,2,joint+b'1',4)
  base=words(11,m,k,n,1,0)+fp(b)+words(len(desc))+desc
  reply=call(p,2,base+words(0)+fp([2])+words(((m-1)<<16)|(k-1))+fp([-1]))
  for j in range(n):
   expect[j]+=2*b[j]
   expect[(m-1)*n+j]-=b[(k-1)*n+j]
  assert list(struct.unpack("<%df"%(m*n),reply[16:]))==expect
  for bad in [words(m<<16,0),words(k,0),words(0)]:
   call(p,2,base+bad,4)
 # Constant panel records, routed via a resident input slot.
 payload=words(6,4,16,8,3,0,5)+b'\0'+words(0x40000000)+b'\0'+words(0x40400000)+b'\0'+words(0x40400000)
 assert call(p,2,words(16,0,0)+payload)==words(len(payload))
 out=call(p,2,words(17,0,len(payload),3,0))
 assert out[16:]==struct.pack('<32f',*([96.]*32))
 # The two-input stream is interrupted, resumed and read out of order.
 key=0x15678234
 upload=words(12,4,16,8,1,0)+payload[24:]
 def transfer(pos,size):
  piece=upload[pos:pos+size]
  assert call(p,2,words(18,key,len(upload),pos)+piece)==words(key,pos+len(piece))
 transfer(0,11)
 call(p,2,words(19,key),4)
 call(p,2,words(18,key,len(upload),12)+bytes(1),4)
 call(p,2,words(18,key,130<<20,0)+bytes(1),4)
 transfer(11,5);transfer(11,5);transfer(16,len(upload))
 call(p,2,words(19,key+1),4)
 call(p,2,words(20,key,0,4),4)
 result=call(p,2,words(19,key))
 assert result==call(p,2,words(19,key))
 assert unpack(result)[4:]==(128,key)
 call(p,2,words(20,key,125,4),4)
 call(p,2,words(20,key,0,524289),4)
 for i in [64,0,32,96]:
  assert call(p,2,words(20,key,i,32))==words(key,i)+struct.pack('<8f',*([96.]*8))
 # Going back to the ordinary interface releases the overlaid RAM.
 call(p,2,words(17,0,len(payload),3,0),4)
 call(p,2,words(19,key),4)
 print('verified dense and compressed products',flush=True)
if __name__=='__main__':
 with tempfile.TemporaryDirectory() as d:
  image=Path(d)/'sd.img';makecard(image)
  boot(image,1,True)
  boot(image,2,False)
  with open(image,'r+b') as f:
   f.seek((first+65*spc+2)*512+10);b=f.read(1);f.seek(-1,1);f.write(bytes([b[0]^1]))
  boot(image,1,False)
  print('PASS boot, application, rejection, update, reboot, fallback')
