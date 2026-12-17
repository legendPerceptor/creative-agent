"""Run the offline review interaction test in a local, isolated headless Chrome."""
import pathlib
import subprocess
import sys
import tempfile

probe = """
<script>
(async function(){
try {
 const cards=()=>Array.from(document.querySelectorAll('#grid article'));
 const assert=(pass,msg)=>{if(!pass)throw new Error(msg)};
 assert(cards().length===16, 'cards');
 assert(document.getElementById('count').textContent==='06','six picks');
 document.querySelector('[data-filter="picked"]').click();
 assert(cards().length===6,'filter');
 cards()[0].querySelector('.meta button').click();
 assert(cards().length===5,'toggle');
 document.getElementById('reset').click();
 assert(cards().length===6,'reset');
 document.querySelector('[data-filter="similar"]').click();
 assert(cards().length===16,'burst list');
 cards()[0].querySelector('figure button').click();
 assert(document.querySelector('dialog').open,'preview');
 const first=document.getElementById('filename').textContent;
 document.getElementById('next').click();
 assert(document.getElementById('filename').textContent!==first,'navigation');
 document.getElementById('close').click();
 const input=document.getElementById('q');
 input.value='Scene_02';input.dispatchEvent(new Event('input'));
 assert(cards().length===2,'search');
 assert(document.documentElement.scrollWidth<=innerWidth,'overflow');
 let payload;
 URL.createObjectURL=b=>{payload=b;return 'blob:fake'};
 HTMLAnchorElement.prototype.click=()=>{};
 document.getElementById('export').click();
 const result=JSON.parse(await payload.text());
 assert(result.ids.length===6 && result.revision.length===64,'export');
 document.body.textContent="CREATIVE_REVIEW_OK";
}catch(e){document.body.textContent='CREATIVE_REVIEW_FAIL '+String(e)}
})();
</script>
"""
chrome = sys.argv[1]
binary = pathlib.Path("dist/creative.exe" if sys.platform == "win32" else "dist/creative").resolve()
with tempfile.TemporaryDirectory() as folder:
    root = pathlib.Path(folder)
    demo = root / "demo"
    subprocess.run([str(binary), "demo", "--out", str(demo)], check=True, stdout=subprocess.DEVNULL)
    review = demo / "work/job-demo/review.html"
    test = review.with_name("test.html")
    test.write_text(review.read_text(encoding="utf8").replace("</body>",probe + "</body>"), encoding="utf8")
    for width in (390, 1280):
        p = subprocess.run([chrome, "--headless", "--disable-gpu", "--disable-background-networking",
                            "--no-first-run", "--disable-sync", "--user-data-dir="+str(root/"chrome"),
                            "--window-size="+str(width)+",920", "--virtual-time-budget=2000",
                            "--dump-dom", test.as_uri()], timeout=30, capture_output=True, check=True)
        assert b"<body>CREATIVE_REVIEW_OK" in p.stdout, p.stdout[-240:]
        print("review interaction checks passed", width)
