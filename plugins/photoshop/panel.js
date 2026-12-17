'use strict';
const ps=require("photoshop");
const fs=require("uxp").storage.localFileSystem;
const {snapshot,execute}=require("./handler.js");
const el=id=>document.getElementById(id);
let active=null;
const message=s=>{el("status").textContent=s};
function controls(busy){
  el("start").disabled=busy;
  el("copy").disabled=busy;
  el("stop").disabled=!active;
}
function stop(text){
  const current=active;
  active=null;
  if(current){
    clearTimeout(current.timer);
    // Revoke only our session. Never overwrite a newer panel binding.
    void write(current.folder,"creative-"+current.binding.session+".closed.json",{closed:true})
      .catch(()=>message("已停止，无法写入关闭标记，请断开服务"));
  }
  controls(false);
  message(text);
}
async function write(folder,name,value,overwrite=false){
  const file=await folder.createFile(name,{overwrite});
  await file.write(JSON.stringify(value));
}
async function poll(s){
  if(active!==s)return;
  if(Date.now()>=s.binding.expires){stop("连接已到期");return}
  try{
    const entries=await s.folder.getEntries();
    for(const file of entries){
      if(active!==s)return;
      const match=/^creative-([a-f0-9]{32})\.request\.json$/.exec(file.name);
      if(!match||!file.isFile||s.handled.has(file.name))continue;
      let r;
      try{r=JSON.parse(await file.read())}catch(_){continue}
      s.handled.add(file.name);
      if(!r||r.id!==match[1]||r.session!==s.binding.session)continue;
      const result=await execute(ps,s.binding,r,()=>active===s);
      await write(s.folder,"creative-"+r.id+".reply.json",result);
      if(active!==s)return;
      if(result.state==="unknown"||result.copy){
        stop(result.state==="unknown"?"结果未确认，请检查文档":"已创建副本，连接已停止");
        return;
      }
      message(r.op+" · "+result.state);
    }
  }catch(e){
    if(active===s)stop("连接中断，请检查文档和目录。"+String(e.message||e));
    return;
  }
  if(active===s)s.timer=setTimeout(()=>poll(s),400);
}
el("stop").addEventListener("click",()=>stop("已停止，已开始的命令可能仍在完成"));
el("start").addEventListener("click",async()=>{
  if(active)return;
  controls(true);
  try{
    const before=snapshot(ps.app.activeDocument);
    const folder=await fs.getFolder();
    if(!folder){controls(false);return}
    const doc=snapshot(ps.app.activeDocument);
    if(before.id!==doc.id)throw new Error("活动文档已切换，请重试");
    const entries=await folder.getEntries();
    if(entries.some(e=>!/^creative-([a-f0-9]{32}\.(request|reply)|[a-z0-9-]{8,96}\.closed|session)\.json$/.test(e.name)&&e.name!==".DS_Store"))
      throw new Error("请使用单独的空目录");
    // Session is a freshness tag. Access control comes from private directory permissions.
    const session=Date.now().toString(36)+"-"+Math.random().toString(36).slice(2);
    const binding={session,document:doc.id,expires:Date.now()+900000,allow_copy:!!el("copy").checked};
    await write(folder,"creative-session.json",binding,true);
    const s={folder,binding,handled:new Set(entries.map(e=>e.name))};
    active=s;
    el("copy").checked=false;
    controls(true);
    message("已连接 · "+doc.name+" · "+(binding.allow_copy?"允许副本":"只读"));
    void poll(s);
  }catch(e){stop(String(e.message||e))}
});
