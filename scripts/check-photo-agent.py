"""Use synthetic data to verify local RAW rendering and cache behavior."""
import json,sys,subprocess,time,urllib.request
from pathlib import Path
exe=Path(sys.argv[1]).resolve()
decoder=Path(sys.argv[2]).resolve()
args=['--input','dist/raw-test/input','--work','dist/raw-test/work','--raw-decoder',decoder]
messages=[dict(jsonrpc='2.0',id=1,method='initialize',params={'protocolVersion':'2025-06-18'}),
          dict(jsonrpc='2.0',method='notifications/initialized')]
for name,extra in [('photo_preview',{}),('photo_region',dict(x=250,y=50,w=160,h=240))]:
    messages.append(dict(jsonrpc='2.0',id=len(messages),method='tools/call',params={'name':name,'arguments':dict(source='dng1',asset='P0001',develop=True,**extra)}))
result=subprocess.run([exe,'serve',*args],input=''.join(json.dumps(m)+'\n' for m in messages),text=True,capture_output=True,check=True)
responses=result.stdout.splitlines()
assert len(responses)==3
for row in responses[1:]:
    payload=json.loads(row)['result']['content']
    info=json.loads(payload[0]['text'])
    assert info['evidence']['source']=='libraw' and payload[1]['mimeType']=='image/jpeg'
    print('MCP',info['evidence']['level'],info['evidence']['source'])
with subprocess.Popen([exe,'studio',*args,'--id','dng1'],stdout=subprocess.PIPE,text=True) as p:
    try:
        url=p.stdout.readline().strip()
        assert url.startswith('http://127.0.0.1:')
        opener=urllib.request.build_opener(urllib.request.ProxyHandler({}))
        def fetch(name):
            with opener.open(url+name,timeout=15) as r:
                return r.read()
        assert b'P0001' in fetch('')
        for name in ['P0001.jpg','P0001-preview.jpg','P0001-full.jpg','P0001-full.jpg']:
            start=time.perf_counter()
            b=fetch(name)
            assert b[:2]==b'\xff\xd8'
            print(name,round(1000*(time.perf_counter()-start),2),'ms')
    finally:
        if p.poll() is None: p.terminate()
