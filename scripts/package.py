"""Package existing builds, examples and notes. Never bundle any user workspace."""
from hashlib import sha256
from pathlib import Path
import subprocess
import zipfile

root = Path(__file__).resolve().parents[1]
dist = root / "dist"
output = dist / "packages-photo"
output.mkdir(exist_ok=True)
go = Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
version = "0.2.0"
artifacts = []


def add_tree(z, directory, allowed):
    for p in sorted((root / directory).rglob("*")):
        if p.is_file() and not p.is_symlink() and p.suffix in allowed:
            z.write(p, p.relative_to(root).as_posix())


def package(suffix, files):
    target = output / f"creative-{version}-{suffix}.zip"
    with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED, compresslevel=7) as bundle:
        for path, name in files:
            bundle.write(path, name)
        bundle.write(root / "README.md", "README.md")
        bundle.write(go / "LICENSE", "GO-LICENSE.txt")
        add_tree(bundle, "docs", {".md", ".png"})
        add_tree(bundle, "examples", {".json", ".toml"})
        add_tree(bundle, "plugins/photoshop", {".js", ".html", ".json"})
    with zipfile.ZipFile(target) as check:
        assert check.testzip() is None
        assert not any("job-" in p or ".DS_Store" in p for p in check.namelist())
    artifacts.append(target)


for osname in ["darwin", "windows", "linux"]:
    for arch in ["amd64", "arm64"]:
        ext = ".exe" if osname == "windows" else ""
        package(f"{osname}-{arch}", [(dist / f"creative-{osname}-{arch}{ext}", f"creative{ext}")])
package("policy", [(dist / name, name) for name in ["policy.wasm", "policy-wasi.wasm"]] +
        [(go / "lib/wasm/wasm_exec.js", "wasm_exec.js")])
source = output / f"creative-{version}-source.zip"
with zipfile.ZipFile(source, "w", zipfile.ZIP_DEFLATED, compresslevel=7) as z:
    for file in ["README.md", ".gitignore", "go.mod"]:
        z.write(root / file, file)
    for directory in ["bridge", "cmd", "docs", "examples", "internal", "photo", "plugins", "publishing",
                      "runtime", "scripts", "video"]:
        add_tree(z, directory, {".go", ".js", ".html", ".json", ".toml", ".py", ".mjs", ".cjs",
                                ".md", ".png", ".sh", ".ps1"})
with zipfile.ZipFile(source) as check:
    assert check.testzip() is None
artifacts.append(source)
(output / "SHA256SUMS.txt").write_text(
    "".join(f"{sha256(p.read_bytes()).hexdigest()}  {p.name}\n" for p in artifacts), encoding="ascii")
print("Validated", len(artifacts), "archives in", output)
