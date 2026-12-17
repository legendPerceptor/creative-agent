// Node smoke test for the same pure decision function exported to JS hosts.
import {readFileSync} from 'node:fs';
import {pathToFileURL} from 'node:url';
import {execFileSync} from 'node:child_process';
import {join} from 'node:path';
import assert from 'node:assert/strict';
import {webcrypto} from 'node:crypto';
globalThis.crypto ??= webcrypto;
const root = execFileSync('go',['env','GOROOT'],{encoding:'utf8'}).trim();
await import(pathToFileURL(join(root,'lib','wasm','wasm_exec.js')));
const go = new Go();
const {instance}= await WebAssembly.instantiate(readFileSync('dist/policy.wasm'),go.importObject);
void go.run(instance);
for (const name of ['decision','observation']) {
  const input=readFileSync('examples/'+name+'.json','utf8');
  const native=JSON.parse(execFileSync(process.platform==='win32'?'dist/creative.exe':'dist/creative',['decide'],{input,encoding:'utf8'}));
  const viaJS=JSON.parse(globalThis.creativeDecide(input));
  assert.deepEqual(viaJS,native);
  console.log(name,viaJS.step,'OK');
}
assert.ok(JSON.parse(creativeDecide('{}')).error);
process.exit(0);
