# Creative Agent Runtime · 0.2.0 摄影预览版

[摄影 Agent 与选片室指南](docs/photography.md) · 新增 A/B 同步放大、快捷键、星级、按需加载与可选 LibRaw 显影。

让 Agent 通过本地 MCP 服务筛选照片、获取有明确覆盖范围的视觉证据、调用受限的编辑操作，并准备发布草稿。核心使用 Go 1.24 标准库。照片初筛可完全离线运行，审美取舍由接入的 Agent 或人完成。

![离线选片工作台，使用程序合成的测试图](docs/review.png)

## 先跑一个演示

从源码目录执行以下命令。已下载平台包时可直接在解压目录执行第二条命令，去掉路径前缀 dist/。

```sh
go build -trimpath -o dist/creative ./cmd/creative
./dist/creative demo --out my-demo
```

Windows 平台包使用 PowerShell。

```powershell
.\creative.exe demo --out my-demo
```

打开 my-demo/work/job-demo/review.html 即可操作。演示会生成 16 张合成风景测试图，包含 8 个场景及其曝光变体。每组默认只推荐一张，最多推荐 6 张。可以查看相似组、按文件名查找、换片和导出选择。演示目录必须是新路径。选片页依赖同目录 JPEG，移动时请带上整个 job-demo 文件夹。

## 用自己的照片

```sh
./dist/creative cull --input "/path/to/photos" --work "/path/to/jobs" --id trip01 --top 30
./dist/creative status --work "/path/to/jobs" --id trip01
```

1. 为输入和输出分别指定两个互不包含的本地目录。仅选择允许 Agent 读取的照片。工作目录须由当前用户独占，不要使用同步网盘或公共可写目录。
2. 打开 jobs/job-trip01/review.html，查看推荐结果与跳过记录。点击“导出清单”保存 selection-xxxxxxxx.json。刷新网页会丢失未导出的修改。
3. 用导出的 JSON 提交选择。系统核对照片集版本、ID 及所选源文件的 SHA-256，写出 jobs/job-final01/selected.json。原片不移动、不删除、不改名、不写标签。

```sh
./dist/creative select --input "/path/to/photos" --work "/path/to/jobs" --id final01 --source trip01 --file "/path/to/selection-xxxxxxxx.json"
```

同一工作目录下，任务 ID 永久绑定首次参数和结果。**重新扫描、修改参数或修改选择时请用新 ID。** 重复提交同一 ID 不会重算已变化的素材目录。ID 限 1–64 个小写英文字母、数字、下划线、短横线，首字符为字母或数字。

### 格式与判断边界

- 支持 JPEG 和 PNG，读取 JPEG 的 EXIF 方向。透明像素按中灰背景计算。未做 ICC 色彩管理。
- 实验性支持部分 ARW、NEF、DNG、CR2 的内嵌 JPEG。需要经典 TIFF 索引及可独立解码的预览。未配置解码器时 RAW 的尺寸、裁切与评分均基于内嵌预览。可通过 --raw-decoder 指定外部 dcraw_emu。无法识别时记录跳过原因。
- 每次扫描最多 5000 个非隐藏文件，单个文件上限 96 MiB，单图最多 6400 万像素，内嵌 JPEG 上限 32 MiB。递归遍历，跳过点号开头的文件和目录以及符号链接。仅处理可信本地素材。
- 技术分来自长边不超过 480px 的缩略图，衡量细节、亮度和明暗截断。颗粒噪声、极简画面、夜景等可能误判。未做闭眼识别或人物身份分析。相似组只用于建议，不会剔除原图。
- raw_recipe 生成独立的 XMP 调整片段，未在 ACR 验证。没有自动套用预设、重写原有 XMP、批量显影或自动人像精修。

## 接入 Agent

Runtime 使用 MCP stdio。将下列配置中的路径换成绝对路径。MCP 客户端直接启动程序，不需要单独启动网络服务。Windows JSON 路径可使用正斜杠。

```json
{
  "mcpServers": {
    "creative": {
      "command": "/absolute/path/to/creative",
      "args": ["serve", "--input", "/absolute/path/to/photos", "--work", "/absolute/path/to/jobs"]
    }
  }
}
```

只配置 --work 时仅开启规划、状态和独立 XMP 等基础工具。按需要添加下列启动参数。工具名以会话中的 tools/list 为准。catalog 显示设计能力，包括尚未接入的操作。

| 参数 | 额外能力 | 注意事项 |
|---|---|---|
| --input DIR | 照片初筛、审美复核队列、联系表、像素裁切、选择清单 | 只读输入目录，导出文件写入工作目录 |
| --video FILE --ffmpeg EXE | 视频 L2–L4 采样、本地发布草稿 | 固定为一份可信视频和一个本机 FFmpeg 可执行文件 |
| --ps-dir DIR | Photoshop 文档信息、预览、副本、锐化副本 | 还需手动加载 UXP 面板，并在面板中绑定当前文档 |
| --resolve -- COMMAND ARGS | Resolve 时间线、轨道和淡入淡出查询 | 末尾命令由操作者配置。需要独立 Resolve MCP 服务 |
| --resolve-frames | 允许临时移动播放头抓帧 | 放在 --resolve 和分隔符 -- 之间 |
| --resolve-edit TIMELINE_ID | 仅指定时间线上的片段淡入参数写入 | 默认关闭，放在分隔符前，仅建议用可丢弃的测试时间线 |

启动参数中的文件、可执行程序和交换目录均由操作者指定。服务本身不会主动把照片或视频上传到云端。MCP 客户端可能把返回的图片、文件名和内容传给其模型服务，请按实际隐私要求配置客户端。工作目录、交换目录和缩略图会保留，需要自行管理生命周期。

## 视频与剪辑

```sh
./dist/creative frames --video "/path/to/clip.mp4" --ffmpeg "/path/to/ffmpeg" --start 0 --end 24 --stride 3 --out sheet.jpg
./dist/creative resolve --mode discover -- /path/to/python /path/to/davinci-resolve-mcp/src/server.py
```

视频按解码显示顺序从 0 编号，区间左闭右开，每次最多 12 帧。上面的命令采样 0、3、6、9、12、15、18、21 帧。单帧 L2，稀疏 L3，连续多帧 L4。FFmpeg 需包含 select、scale、PNG 编码器及相应解码器。支持尝试 MP4、MOV、M4V、MKV、WebM、AVI。没有音频、PTS 或 VFR 对齐。Resolve 使用时间线绝对帧，不要直接传文件的相对帧号。

## 开发与交付

- [Agent 操作手册](docs/agent.md) · 工作流、MCP 调用、异常恢复
- [宿主接入](docs/adapters.md) · Resolve、Photoshop、FFmpeg 和发布边界
- [架构与移植](docs/architecture.md) · 双路由、五级观察、WASM 和鸿蒙路径
- [验收记录](docs/validation.md) · 实测、模拟、未验证项和复现命令
- [示例决策](examples/decision.json) · 运行 creative decide 从标准输入读取 JSON，只模拟路由

在 Windows 可运行 scripts/build.ps1 构建，其他桌面环境可运行 sh scripts/build.sh。基础验证命令为 go test ./... 和 go vet ./...。无第三方 Go 模块。脚本中的 Node、Python 与 Python MCP SDK 仅供额外验证。平台包不内置 Adobe、Resolve、FFmpeg 或第三方 MCP 服务。
