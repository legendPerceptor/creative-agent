"""Synthetic throughput check. No need for Python image libraries."""
import json
import pathlib
import shutil
import subprocess
import sys
import tempfile
import time

binary = pathlib.Path("dist/creative.exe" if sys.platform == "win32" else "dist/creative").resolve()
with tempfile.TemporaryDirectory() as d:
    folder = pathlib.Path(d) / 'demo'
    subprocess.run([str(binary), 'demo', '--out', str(folder)], check=True, stdout=subprocess.DEVNULL)
    sources = sorted((folder / "scenes").glob("*.jpg"))
    synthetic = folder / "synthetic"
    synthetic.mkdir()
    for k in range(500):
        shutil.copyfile(sources[k % len(sources)], synthetic / f"test{k:04d}.jpg")
    start = time.perf_counter()
    proc = subprocess.run([str(binary), "cull", "--input", str(synthetic), "--work", str(folder / "work"),
                           "--id", "batch", "--top", "30"], check=True, stdout=subprocess.PIPE)
    duration = time.perf_counter() - start
    result = json.loads(proc.stdout)["result"]["value"]
    assert result["photos"] == 500 and result["groups"] == result["picks"] == 8, result
    print(json.dumps({"elapsed_seconds":round(duration,2), "resolution":"900x600", **result}))
