# 摄影 Agent 与选片室 · 0.2.0

主流程使用本地程序进行技术初筛和文件校验，接入的视觉 Agent 负责审美和取舍，用户可在选片室复核。整个过程不需要启动 Adobe Bridge，也不自动改写 RAW、已有 XMP 或 Bridge 星级。

## 本机试用

已有演示可直接打开 dist/photo-studio/index.html。它使用 16 张合成测试图和离线 JPEG，不需要启动端口。以下命令从源码根目录运行，下载的二进制包可去掉 dist/。

```sh
./dist/creative cull --input "/path/to/shoot" --work "/path/to/jobs" --id shoot01 --top 30 --raw-decoder /opt/homebrew/bin/dcraw_emu
./dist/creative studio --input "/path/to/shoot" --work "/path/to/jobs" --id shoot01 --raw-decoder /opt/homebrew/bin/dcraw_emu
```

第二条命令需要已完成的初筛。用浏览器打开终端输出的本机临时地址。服务只监听 127.0.0.1，按任务限制素材 ID，使用随机路径，退出按 Ctrl+C。不要分享地址。桌面客户端和浏览器必须在同一台机器上。选片室仅提供只读 GET；标记操作在网页内进行，关闭前务必导出。

- 单张查看按 C 切换双图，默认找同组另一张，单张组以其他照片作参考。Shift 点击底片指定 B。A/B 或点击图片激活一侧。左右方向键切换主图，空格切换适应与 100%，双击切换放大，按住拖动同步比较。两图按相对位置同步，未做特征配准。
- P 选入、U 待定、X 淘汰、1–5 星级、0 清星。淘汰只记标记。原图预览的 100% 指解码图像每像素对应一个 CSS 像素。内嵌预览的 100% 仅对应预览尺寸，使用 RAW 显影按钮可切换到传感器解码图。
- 导出 picks-xxxxxxxx.json 后，用下面命令核对版本、所选原文件 SHA-256 和 ID。selected.json 包含入选照片和星级，feedback.json 保留此次标记和评级。它们不会自动同步到 Adobe 软件，也不会改写素材元数据。

```sh
./dist/creative select --input "/path/to/shoot" --work "/path/to/jobs" --id final01 --source shoot01 --file "/path/to/picks-xxxxxxxx.json"
```

如需离线快照，在 studio 命令末尾追加 --export "/path/to/new-desk"。独立新目录不能放在素材或任务根目录内。会为全部照片生成原尺寸 JPEG，可能占用大量空间。离线模式没有实时 RAW 切换，使用初筛中记录的像素来源。

## 接入 Agent

在 MCP 客户端的 serve 配置中追加 --raw-decoder 和绝对路径。外部解码器可选，由操作者指定受信任的 LibRaw dcraw_emu。不要接受模型提供的可执行文件路径。Windows 和 Linux 上需使用各自平台的解码器。更改解码设置或输入后用新任务 ID，原 ID 只回放之前的结果。

```text
photo_cull_start   {"id":"shoot01","top":30}
job_status         {"id":"shoot01"}
photo_review_plan  {"source":"shoot01","vision":true,"budget":80}
photo_sheet        {"source":"shoot01","ids":["P0001","P0002"]}
photo_preview      {"source":"shoot01","asset":"P0001","develop":false}
photo_preview      {"source":"shoot01","asset":"P0001","develop":true}
photo_region       {"source":"shoot01","asset":"P0001","develop":true,"x":40,"y":40,"w":200,"h":200}
photo_select       {"id":"final01","source":"shoot01","revision":"<从 photo_list 取得>","ids":["P0001"],"stars":{"P0001":5},"marks":{"P0001":"keep","P0002":"reject"}}
```

示例中的 develop=true 仅适用于 RAW。第一次读取 photo_preview 的 value.width 和 value.height 是当前取证源尺寸，render_width 和 render_height 是传回的缩放尺寸。裁切使用源坐标，切换解码方式后请重新定位，两个画面的方向、裁切、颜色可能不同。Agent 应按审美任务和预算决定是否升级。技术分不代表作品优劣。没有视觉模型时使用人工复核。

## 预览路径与限制

1. JPEG、PNG 解码后生成长边不超过 480 的底片。RAW 尝试经典 TIFF 索引的内嵌 JPEG。若没有预览或长边小于 480，且已配置 LibRaw，则尝试显影。已识别扩展名包含 ARW、NEF、DNG、CR2、CR3、RAF、RW2、ORF、PEF、SRW，实际机型支持取决于文件与解码器。
2. LibRaw 路径把已核对的 RAW 字节写入临时私有目录，用相机白平衡选项生成 8 位 sRGB PPM，转换成预览，随后清理临时副本。每次外部进程限 45 秒。单文件上限 96 MiB，图像上限 6400 万像素。没有 ACR 配置文件、Adobe XMP 调整回放、屏幕 ICC 管理、AI 蒙版或最终色彩验收。
3. 选片室按需提供 1600 像素预览或全尺寸 JPEG。单会话缓存最多 20 项、64 MiB 压缩预览。首次解码会验证文件摘要，缓存命中只检查大小和修改时间。提交清单再次核对入选文件摘要。预览不同于源 RAW，也不是无损母版。
4. Adobe Bridge 可作为人工复核工具，特别是已有 Adobe 工作流的项目。这里尚未自动调用 Bridge。参考 [Adobe 的缩略图与预览设置](https://helpx.adobe.com/bridge/desktop/workspaces-and-panels/adjust-content-panel-display.html)。

## 验证

在 macOS arm64 用合成 Bayer DNG 测试了真实 LibRaw 解码、MCP 单图和局部裁切以及本地预览服务。单次 960×640 测试中，全尺寸预览首次约 50 ms，缓存命中约 0.5 ms，仅供链路参考，未与 Bridge 跑同场基准。Chrome 隔离配置下的 1360 和 390 像素窗口通过对比、快捷键、评分和清单回读。尚无实拍 RAW 的速度或准确率数据。

```sh
mkdir -p dist/raw-test/input
python3 scripts/make-test-dng.py dist/raw-test/input/sensor.dng
./dist/creative cull --input dist/raw-test/input --work dist/raw-test/work --id dng1 --raw-decoder /opt/homebrew/bin/dcraw_emu
python3 scripts/check-photo-agent.py dist/creative /opt/homebrew/bin/dcraw_emu
python3 scripts/check-studio.py dist/creative /path/to/chrome
```
