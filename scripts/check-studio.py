"""Round trip desktop selection through the generated standalone desk and CLI."""
import json,sys,tempfile,subprocess,re
from pathlib import Path
binary=Path(sys.argv[1]).resolve()
chrome=sys.argv[2]
test="""
<script>
(async()=>{
 try{
  const check=(ok,name)=>{if(!ok)throw Error(name)};
  const press=k=>window.dispatchEvent(new KeyboardEvent('keydown',{key:k}));
  check(panes.length===2,'split');
  press('b');press('p');press('5');press('a');press('x');
  check(focus().id==='P0009'&&marks.P0009==='reject'&&stars.P0010===5,'mark');
  $('one').click();check(zoom===1,'zoom');$('two').click();
  check(zoom===2,'zoom 2');press('c');check(panes.length===1,'single');
  press('ArrowRight');check(focus().id==='P0010','move');
  check(document.documentElement.scrollWidth<=innerWidth,'width');
  let payload;
  URL.createObjectURL=v=>{payload=v;return 'blob:test'};
  HTMLAnchorElement.prototype.click=()=>{};
  $('export').click();document.body.textContent='OK_DATA='+await payload.text();
 }catch(e){document.body.textContent='FAILED '+String(e)}
})();
</script>
"""
with tempfile.TemporaryDirectory() as tmp:
    base=Path(tmp)
    def call(*args):
        subprocess.run([binary,*args],stdout=subprocess.DEVNULL,check=True)
    call('demo','--out',base/'demo')
    common=['--input',base/'demo/scenes','--work',base/'demo/work']
    call('studio',*common,'--id','demo','--export',base/'desk')
    check=base/'desk/check.html'
    check.write_text((base/'desk/index.html').read_text().replace('</body>',test+'</body>'))
    for width in (1360,390):
        proc=subprocess.run([chrome,'--headless','--disable-gpu','--disable-background-networking','--no-first-run','--disable-sync',
            '--user-data-dir='+str(base/'chrome'),'--window-size='+str(width)+',890','--virtual-time-budget=1200','--dump-dom',check.as_uri()],
            timeout=30,check=True,capture_output=True,text=True)
        result=re.search(r'<body>OK_DATA=(.*)</body>',proc.stdout,re.S)
        assert result,proc.stdout[-250:]
        pick=json.loads(result.group(1))
        file=base/'selected.json';file.write_text(json.dumps(pick))
        job='pick'+str(width)
        call('select',*common,'--id',job,'--source','demo','--file',file)
        saved=base/'demo/work'/('job-'+job)
        selected=json.loads((saved/'selected.json').read_text())
        assert next(a['stars'] for a in selected if a['id']=='P0010')==5
        assert json.loads((saved/'feedback.json').read_text())['marks']['P0009']=='reject'
        print(width, 'compare, zoom, keys, rating, feedback roundtrip OK')
