// Exercise a real stdio MCP session and the actual panel JS using fake UXP modules.
const {spawn,execFileSync}=require("node:child_process");
const {createInterface}=require("node:readline");
const fs=require("node:fs");
const path=require("node:path");
const os=require("node:os");
const vm=require("node:vm");
const assert=require("node:assert/strict");
const {once}=require("node:events");
const root=fs.mkdtempSync(path.join(os.tmpdir(),"creative-exchange-"));
const dir=path.join(root,"exchange");
fs.mkdirSync(dir);
const binary=path.resolve(process.platform==="win32"?"dist/creative.exe":"dist/creative");
const file = name => ({
  name,isFile:true,
  read: async()=>fs.readFileSync(path.join(dir,name),"utf8"),
  write: async text=>fs.writeFileSync(path.join(dir,name),text)
});
const folder={
  getEntries:async()=>fs.readdirSync(dir).map(file),
  createFile:async(name,{overwrite})=>{
    if(!overwrite&&fs.existsSync(path.join(dir,name)))throw new Error("conflict");
    return file(name);
  }
};
const controls={};
const document={getElementById:id=>controls[id]??={addEventListener:(event,callback)=>controls[id][event]=callback}};
const uxp={storage:{localFileSystem:{getFolder:async()=>folder}}};
const source={id:100,name:"Fixture",width:900,height:600,layers:[{}],activeHistoryState:{id:5}};
let writes=0;
const ps={
  app:{activeDocument:source},
  core:{executeAsModal:async cb=>cb()},
  imaging:{
    getPixels:async()=>({imageData:{dispose(){}}}),
    encodeImageData:async()=>fs.readFileSync(path.join(root,"fixture/scenes/Scene_01_A.jpg")).toString("base64")
  }
};
source.duplicate=async name=>{
  writes++;
  const layer={applyUnSharpMask:async(a,r,t)=>assert.deepEqual([a,r,t],[60,1.2,3])};
  const d={...source,id:101,name,activeLayers:[{duplicate:async()=>layer}]};
  ps.app.activeDocument=d;return d;
};
const context={document, require:name=>({photoshop:ps,uxp,"./handler.js":require("../plugins/photoshop/handler.js")})[name],setTimeout,clearTimeout};
vm.runInNewContext(fs.readFileSync("plugins/photoshop/panel.js","utf8"),context);
async function main(){
  execFileSync(binary,["demo","--out",path.join(root,"fixture")],{stdio:"ignore"});
  document.getElementById("copy").checked=true;
  await controls.start.click();
  assert.ok(controls.status.textContent.includes("已连接"));
  const child=spawn(binary,["serve","--work",path.join(root,"work"),"--ps-dir",dir],{stdio:["pipe","pipe","inherit"]});
  const iter=createInterface({input:child.stdout})[Symbol.asyncIterator]();
  let id=0;
  async function rpc(method,params,notify=false){
    const req={jsonrpc:"2.0",method,params};if(!notify)req.id=++id;
    child.stdin.write(JSON.stringify(req)+"\n");
    if(!notify) {
      const {value}=await iter.next();
      const reply=JSON.parse(value);assert.equal(reply.id,id);return reply.result;
    }
  }
  async function call(name,args){
    const result=await rpc("tools/call",{name,arguments:args});
    assert.ok(!result.isError,JSON.stringify(result).slice(0,300));
    return [JSON.parse(result.content[0].text),result.content[1]];
  }
  try{
    await rpc("initialize",{protocolVersion:"2025-06-18"});
    await rpc("notifications/initialized",{},true);
    const [read]=await call("ps_inspect",{});
    const target={session:read.value.session,document:read.value.source.id,history:read.value.source.history};
    const [,img]=await call("ps_preview",target);
    assert.equal(img.mimeType,"image/jpeg");
    const edit={...target,id:"copy",amount:60,radius:1.2,threshold:3};
    const [a]=await call("ps_sharpen_copy",edit);
    assert.equal(a.state,"verified");
    assert.equal(a.result.value.copy.id,101);
    assert.deepEqual((await call("ps_sharpen_copy",edit))[0],a);
    assert.equal(writes,1);
    assert.ok(controls.status.textContent.includes("已创建副本"));
    console.log("MCP → folder → panel JS → mock UXP → evidence OK");
  }finally{
    child.stdin.end();if(child.exitCode===null)await once(child,"exit");
  }
}
main().catch(e=>{console.error(e);process.exitCode=1}).finally(()=>{
  controls.stop.click();
  fs.rmSync(root,{recursive:true,force:true});
});
