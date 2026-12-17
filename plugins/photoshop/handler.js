'use strict';
// Pure adapter logic is injectable for host contract tests. No script evaluation.
function snapshot(doc) {
  if (!doc) throw new Error("没有活动文档");
  const s = {id:doc.id, history:doc.activeHistoryState.id, name:doc.name,
             width:doc.width, height:doc.height, layers:doc.layers.length};
  if (![s.id,s.history,s.width,s.height].every(v=>Number.isInteger(v)&&v>0))
    throw new Error("无法读取文档版本");
  return s;
}

async function execute(ps, binding, r, live) {
  const reply = {session:binding.session, id:r.id, state:"rejected"};
  const edit = r.op==="ps.duplicate" || r.op==="ps.sharpen_copy";
  let started = false;
  function check() {
    const now=Date.now();
    if (!live() || !Number.isSafeInteger(r.deadline) || now>=r.deadline ||
        now>=binding.expires || r.deadline>binding.expires || r.session!==binding.session ||
        r.document!==binding.document || (edit&&!binding.allow_copy))
      throw new Error("会话无效、过期或未授权");
    const d=ps.app.activeDocument, state=snapshot(d);
    if(state.id!==binding.document || (r.op!=="ps.inspect" && state.history!==r.history))
      throw new Error("文档或历史状态发生变化");
    return d;
  }
  try {
    const source=check();
    reply.source=snapshot(source);
    if (r.op==="ps.inspect") return {...reply,state:"ok"};
    if (r.op==="ps.preview") {
      const {width,height}=reply.source;
      const scale=Math.min(1,1280/Math.max(width,height));
      const p=await ps.imaging.getPixels({
        documentID:source.id,componentSize:8,colorSpace:"RGB",applyAlpha:true,
        targetSize:{width:Math.max(1,Math.round(width*scale)),height:Math.max(1,Math.round(height*scale))}
      });
      try {
        reply.preview=await ps.imaging.encodeImageData({imageData:p.imageData,base64:true});
      } finally { p.imageData.dispose(); }
      check();
      return {...reply,state:"ok"};
    }
    if (!edit) throw new Error("未知操作");
    const sharpen=r.op==="ps.sharpen_copy";
    if(sharpen && !(Number.isInteger(r.amount)&&r.amount>=1&&r.amount<=250&&
       Number.isFinite(r.radius)&&r.radius>=0.1&&r.radius<=5&&
       Number.isInteger(r.threshold)&&r.threshold>=0&&r.threshold<=50))
      throw new Error("锐化参数不合法");
    await ps.core.executeAsModal(async ()=>{
      const original=check();
      started=true;
      const copy=await original.duplicate("Creative "+r.id.slice(0,8),sharpen);
      const assertCopy=()=>{
        if(!live()||Date.now()>=r.deadline||!copy||copy.id===original.id||
           ps.app.activeDocument.id!==copy.id)
          throw new Error("副本未激活或会话已停止");
      };
      assertCopy();
      if(sharpen){
        const layer=await copy.activeLayers[0].duplicate();
        assertCopy();
        layer.name="Creative · Unsharp Mask";
        await layer.applyUnSharpMask(r.amount,r.radius,r.threshold);
        assertCopy();
      }
      reply.copy=snapshot(copy);
      if(snapshot(original).history!==reply.source.history)
        throw new Error("请检查原文档版本");
    },{commandName:"Creative Runtime · 创建副本"});
    return {...reply,state:"ok"};
  } catch(e) {
    delete reply.preview;
    return {...reply,state:started?"unknown":"rejected",message:String(e.message||e)};
  }
}
module.exports={snapshot,execute};
