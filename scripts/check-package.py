"""Verify checksums, host CLI, bundled examples and source rebuild after extraction."""
import hashlib
import json
import os
import platform
from pathlib import Path
import subprocess
import sys
import tempfile
import zipfile

packs = Path(__file__).resolve().parents[1] / "dist/packages-photo"
records = (packs / "SHA256SUMS.txt").read_text(encoding="ascii").splitlines()
assert len(records) == 8
names = {}
for record in records:
    digest, name = record.split("  ")
    assert Path(name).name == name and name not in names
    names[name] = packs / name
    assert hashlib.sha256(names[name].read_bytes()).hexdigest() == digest
    with zipfile.ZipFile(names[name]) as z:
        assert z.testzip() is None
        for p in z.namelist():
            assert not Path(p).is_absolute() and ".." not in Path(p).parts
            assert ".DS_Store" not in p and "job-" not in p

osname = {"Darwin":"darwin", "Linux":"linux", "Windows":"windows"}[platform.system()]
arch = {"arm64":"arm64","aarch64":"arm64","x86_64":"amd64","amd64":"amd64"}[platform.machine().lower()]
ext = ".exe" if os.name=="nt" else ""
with tempfile.TemporaryDirectory() as base:
    work = Path(base)
    host = work/"host"
    with zipfile.ZipFile(next(v for k,v in names.items() if k.endswith(f"-{osname}-{arch}.zip"))) as z:
        z.extractall(host)
    exe = host/("creative"+ext)
    exe.chmod(0o700)
    demo = subprocess.check_output([str(exe),"demo","--out","example"],cwd=host)
    report = json.loads(demo)
    assert (host/"example/work/job-demo/review.html").is_file()
    assert report["state"]=="verified" and report["result"]["value"]["groups"]==8
    for kind,step in [("decision","execute"),("observation","observe"),("live-fallback","align"),("lost-response","reconcile")]:
        q=(host/"examples"/(kind+".json")).read_bytes()
        assert json.loads(subprocess.check_output([str(exe),"decide"],input=q,cwd=host))["step"]==step
    src=work/"src"
    with zipfile.ZipFile(next(v for k,v in names.items() if k.endswith("-source.zip"))) as z:
        z.extractall(src)
    subprocess.run(["go","test","./..."],cwd=src,env={**os.environ,"GOPROXY":"off"},check=True)
    print("Eight SHA-256 checksums and archives OK, native demo and extracted source tests OK.")
