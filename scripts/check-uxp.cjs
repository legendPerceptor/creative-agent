const assert = require("node:assert/strict");
const {execute} = require("../plugins/photoshop/handler.js");
function fixture() {
  const state={copies:0,calls:[],disposed:false};
  const doc={id:2,name:"source",activeHistoryState:{id:33},width:2400,height:1000,layers:[{}]};
  const ps={app:{activeDocument:doc},core:{executeAsModal: async cb=>cb()},imaging:{
    getPixels:async o=>({imageData:{dispose:()=>state.disposed=true}}),
    encodeImageData:async()=>"/9j/test"
  }};
  doc.duplicate=async(name,merge)=>{
    state.copies++;
    const layer={applyUnSharpMask:async(...args)=>state.calls.push(args)};
    const copy={...doc,id:3,name,activeLayers:[{duplicate:async()=>layer}]};
    ps.app.activeDocument=copy;
    return copy;
  };
  const binding={session:"test-session",document:2,expires:Date.now()+20000,allow_copy:true};
  const r={...binding,id:"a".repeat(32),op:"ps.sharpen_copy",deadline:Date.now()+10000,
           amount:80,radius:1.2,threshold:3,history:33};
  return {state,ps,r,binding};
}

(async()=>{
  for (const mutate of [
    f=>f.r.document++, f=>f.binding.allow_copy=false, f=>f.r.history++,
    f=>f.r.deadline=1, f=>f.r.op="ps.delete", f=>f.r.amount=400,
    f=>f.ps.app.activeDocument.id=9, f=>f.r.radius=null,
    f=>f.ps.core.executeAsModal=async cb=>{f.ps.app.activeDocument.activeHistoryState.id++;await cb()}
  ]) {
    const f=fixture();mutate(f);
    assert.equal((await execute(f.ps,f.binding,f.r,()=>true)).state,"rejected");
    assert.equal(f.state.copies,0);
  }
  const f=fixture();
  const send=op=>execute(f.ps,f.binding,{...f.r,op},()=>true);
  assert.equal((await send("ps.inspect")).source.id,2);
  assert.equal((await send("ps.preview")).preview,"/9j/test");
  assert.equal(f.state.disposed,true);
  const result=await send("ps.sharpen_copy");
  assert.equal(result.state,"ok");
  assert.equal(result.copy.id,3);
  assert.deepEqual(f.state.calls,[[80,1.2,3]]);
  assert.equal((await send("ps.sharpen_copy")).state,"rejected");
  const bad=fixture();
  bad.ps.app.activeDocument.duplicate=async()=>bad.ps.app.activeDocument;
  assert.equal((await execute(bad.ps,bad.binding,bad.r,()=>true)).state,"unknown");
  console.log("UXP handler mock contracts OK");
})().catch(e=>{console.error(e);process.exitCode=1});
