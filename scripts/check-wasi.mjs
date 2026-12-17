import { WASI } from "node:wasi";
import { readFileSync, openSync, closeSync, mkdtempSync, rmSync } from "node:fs";
import { join } from "node:path";
import { tmpdir } from "node:os";
import { execFileSync } from "node:child_process";
import assert from "node:assert/strict";
const wasm = await WebAssembly.compile(readFileSync("dist/policy-wasi.wasm"));
const dir=mkdtempSync(join(tmpdir(),"creative-wasi-"));
try{
  for (const kind of ["decision","observation"]) {
    const file="examples/"+kind+".json";
    const output=join(dir,kind+".json");
    const stdin=openSync(file,"r"),stdout=openSync(output,"w");
    try {
      const wasi=new WASI({version:"preview1",stdin,stdout,returnOnExit:true});
      const instance=await WebAssembly.instantiate(wasm,{wasi_snapshot_preview1:wasi.wasiImport});
      assert.equal(wasi.start(instance),0);
    } finally {closeSync(stdin);closeSync(stdout)}
    const native=execFileSync(process.platform==="win32"?"dist/creative.exe":"dist/creative",["decide"],{input:readFileSync(file)});
    assert.deepEqual(JSON.parse(native),JSON.parse(readFileSync(output,"utf8")));
    console.log("WASI",kind,"OK");
  }
}finally{rmSync(dir,{recursive:true,force:true})}
