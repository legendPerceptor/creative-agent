# 宿主接入与边界

## Resolve MCP

适配本机 davinci-resolve-mcp 快照 42ed21d1 的 compound 工具名和普通对象返回格式。检查当前 Python 环境已安装该项目的依赖。使用默认 stdio 服务，避免 --full、网络传输与额外的返回包装。

```sh
./dist/creative resolve --mode discover -- ../davinci-resolve-mcp/venv/bin/python ../davinci-resolve-mcp/src/server.py
./dist/creative serve --work "./work/jobs" --resolve -- ../davinci-resolve-mcp/venv/bin/python ../davinci-resolve-mcp/src/server.py
```

第二个命令由 MCP 客户端启动，示例路径需替换为本机可写工作目录与实际服务文件。Windows 使用对应的 python.exe 和 server.py。服务命令由操作者配置，Agent 不能改变它。

1. 先通过 resolve_inspect 取得当前时间线 ID、起始帧和结束帧。查询宿主可能拉起 Resolve。发现能力时只做握手和 tools/list，不能据此推断具体 Resolve 版本已支持每个动作。
2. resolve_items 读取指定视频轨道。轨道索引从 1 开始。每轨最多返回 500 项。使用返回的稳定片段 ID 进行定位。
3. 若允许短暂移动播放头，可在 --resolve 后、分隔符 -- 前增加 --resolve-frames。resolve_frame 调用前后会检查时间线身份和边界。任意额外恢复警告导致失败，请人工核对播放头。播放中不自动暂停，不自动重试。单次 CLI 可使用 resolve --mode frame --timeline ID --frame 90001 --out NEW.jpg -- COMMAND ARGS。
4. 如需验证写入，在 Resolve 内手动建立可丢弃的测试时间线，先读取其 ID。只在测试会话中增加 --resolve-edit TIMELINE_ID。确保该时间线处于活动状态，期间不进行其他编辑。退出服务即取消该授权。仅支持可读取 GetFades 且支持 SetFades 的宿主和片段类型。

```text
resolve_inspect     {}
resolve_items       {"timeline":"<当前时间线 ID>","track":1}
resolve_fades       {"timeline":"<当前时间线 ID>","track":1,"item":"<片段 ID>"}
resolve_set_fade_in {"id":"fade01","timeline":"<当前时间线 ID>","track":1,"item":"<片段 ID>","revision":"<上一步版本>","frames":12}
resolve_frame       {"timeline":"<当前时间线 ID>","frame":90001}
```

版本包含时间线、轨道、片段信息与原有淡入淡出值。写前读回并比对，淡入和淡出之和不能超过片段长度。写后检查目标、淡入和保留的淡出。该操作无自动撤销或恢复原时间线功能，宿主内也没有跨多次 MCP 调用的原子锁。只在独立测试时间线上试用。故障后用 resolve_fades 对账。

## Photoshop UXP

插件源码在 plugins/photoshop。需要 Photoshop 25+ 以及能加载本地开发插件的 UXP Developer Tool。尚未实机加载验收。

1. 建立当前用户独占、非云同步的空目录，和照片、任务目录互相分离。所有能写入此目录的进程都必须可信。
2. 在 UXP Developer Tool 中添加 plugins/photoshop/manifest.json，加载面板。首次使用请准备不含私人内容的测试文档。插件只请求通过选择器访问本地目录。
3. MCP 客户端启动 creative serve --work JOBS --ps-dir EXCHANGE。打开文档，点击面板的“选择交换目录并连接”，选择同一 EXCHANGE。默认只读，允许创建副本需要在开始前勾选。每次绑定最多 15 分钟，限当前文档。创建一份副本后停止。
4. ps_inspect 的 value.session、value.source.id、value.source.history 对应后续请求的 session、document、history。切换文档或历史状态后重新查询，禁止猜测 ID。

```text
ps_inspect      {}
ps_preview      {"session":"<会话>","document":123,"history":456}
ps_duplicate    {"id":"copy01","session":"<会话>","document":123,"history":456}
ps_sharpen_copy {"id":"sharp01","session":"<会话>","document":123,"history":456,"amount":60,"radius":1.2,"threshold":3}
```

两种副本操作任选其一。ps_duplicate 保留图层。ps_sharpen_copy 先创建合并可见内容的未保存文档，再复制一层并做 USM 锐化。参数范围为数量 1–250、半径 0.1–5 px、阈值 0–50。原文档不保存、不合并。预览通过合成像素生成长边不超过 1280 的 JPEG。新副本需要在面板中重新绑定才能预览。出现部分失败时，可能已创建副本，先检查当前文档。

**隐私和失败处理** 交换目录保存明文 JSON、文档名及 base64 预览。随机 ID 和时限仅用于新鲜度与请求匹配，不能抵御本机恶意写入者。面板每 400 ms 查找请求，单个请求约 15 秒后失效。面板关闭、失焦、宿主忙或不支持当前图像模式都可能导致请求失败或结果未知。停止接收请求不会撤销正在执行的 Photoshop 命令。结束测试后停用面板和服务再清理交换目录。

实现参考 Adobe 的 [Document API](https://developer.adobe.com/photoshop/uxp/ps_reference/classes/document/)、[Layer API](https://developer.adobe.com/photoshop/uxp/ps_reference/classes/layer/)、[Imaging API](https://developer.adobe.com/photoshop/uxp/2022/ps_reference/media/imaging/)、[插件文件选择器](https://developer.adobe.com/photoshop/uxp/2022/uxp-api/reference-js/modules/uxp/persistent-file-storage/file-system-provider) 和 [Camera Raw XMP 命名空间](https://developer.adobe.com/xmp/docs/xmp-namespaces/crs/)。

## 视频与发布准备

--video 绑定单个可信本地文件，--ffmpeg 由操作者指定。每次观察前后校验整个视频 SHA-256，按解码序号从头选择帧，45 秒是单次 FFmpeg 进程的时间上限，长片尾段可能超时。读第一视频流，忽略音频、字幕和数据流。缩略图每格长边不超过 480，单帧不超过 1280。没有对非方形像素、HDR 等做完整交付色彩处理。临时 PNG 在调用结束后清理。

publish_prepare 使用媒体摘要、平台、账号、标题、正文、可见性、可选封面摘要和定时字段生成指纹。只在本机创建草稿。publishing.Next 是纯决策函数，未接入网络。未来上架前仍需实现账号认证、人工或可信宿主签发授权、媒体全量验收、远端提交去重和结果对账。当前没有上传或发布工具。
