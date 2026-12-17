# 0.1.0 预览版验收记录

测试环境为 macOS arm64、Go 1.24.4、Node 25.8.0。仅使用程序合成的图片与测试视频。没有访问用户照片库、写入 Resolve 时间线、加载 Photoshop 插件或发布到网络。

## 验收摘要

配置合成视频和 FFmpeg 后，用 go test -race -count=1 -json ./... 统计顶层测试项，28 项通过，无失败和跳过。未配置 CREATIVE_TEST_VIDEO 时，默认测试会跳过 TestFFmpeg。路由 JSON、JPEG EXIF 方向和 RAW 预览索引分别进行 60、90、90 秒的单工作线程模糊测试，未发现崩溃。此结论仅覆盖测试输入。

独立 MCP 进程在写入任务意图后被测试脚本中断。新会话重读相同 ID 时返回 in_flight_or_unknown，没有重新派发。另一个后台任务受控取消并保留 cancelled 状态。在同一 MCP 连接空闲 600 秒后，ping、清单读取和相同请求的结果复用均成功，版本摘要保持一致。此测试不代表外部应用挂起、电脑休眠或网络断连后的表现。

八个 ZIP 已通过完整性及 SHA-256 校验。解压本机 arm64 包后运行演示与四种路由示例，解压源码包后关闭模块代理并重新运行 Go 测试。源码里不存放本机媒体或服务器配置。

## 已运行的链路

| 范围 | 验证方法 | 结论 |
|---|---|---|
| 路由及恢复 | Go 表驱动测试、并发检测、无效输入、抢占同一任务 ID、结果丢失 | 本机通过 |
| 照片 | 演示生成、目录扫描、去重、损坏文件、中文路径、EXIF、清单导出与回读、修改源文件后拒绝旧版本 | 本机通过 |
| RAW 预览 | 合成大小端 TIFF、旋转标签、无效指针、模糊测试 | 解析器测试通过，无真实相机兼容性结论 |
| 工作台 | Chrome headless，390 和 1280 像素窗口，筛选、切换、预览、搜索、导出数据 | 自动化通过，另核对桌面截图 |
| MCP | Python MCP SDK 启动编译后的 Go 服务，异步初筛与轮询、分页、预算计划、联系表、裁切、最终选择、XMP | 本机真实 stdio 通过 |
| 视频 | FFmpeg 5.1.1 生成 24 帧 MPEG-4 测试片，L2、L3、L4 采样及越过片尾 | 真实解码通过 |
| 发布 | MCP 生成本地草稿和预览，测试指纹字段变化、过期、回执未知 | 通过，无网络投递 |
| Resolve | 对工作区已有 MCP 服务执行 initialize、tools/list | 发现 37 个工具，未调用真实编辑动作 |
| Resolve 写入 | 双进程模拟、只读默认、错误时间线、陈旧版本、保留淡出、丢失回执再提交 | 模拟通过 |
| Photoshop | 真实 Go MCP 与文件交换，运行面板 JS，模拟 UXP 文件和文档对象 | 模拟通过，未验证 UXP 宿主加载及实际画面 |
| 实时控制 | 模拟帧和点击、目标改变、过期、失焦、掉线、拒绝重复输入 | 仅控制逻辑，无原生桌面接管 |
| 可移植策略 | Node 执行 JS/WASM 与 WASI 测试，比较原生 JSON 结果 | 两种运行时均通过。Node 对 WASI 报实验性提示 |

## 批量性能样本

| 合成输入 | 耗时 | 备注 |
|---|---:|---|
| 500 个 900×600 JPEG，来自 16 个文件的重复副本 | 0.50 秒 | 命中基于文件内容的解码复用，8 个相似组 |
| 500 个字节内容不同的 900×600 JPEG | 11.82 秒 | 88 个相似组，推荐 30 张 |
| 4 个 6000×4000 JPEG | 0.98 秒 | 文件均不同 |

这是单次测量，包含技术评分、分组、缩略图、离线页面与校验，不含生成输入、审美模型和实际修图。合成图呈现相似风景图形，不能据此推断真实照片分组精度、RAW 速度或硬件吞吐上限。即使图像字节不同，也可能被判定为同组。

## 平台状态

| 目标 | 产物 | 验证边界 |
|---|---|---|
| macOS arm64 | 原生命令行 | 本机运行 |
| macOS amd64 | Mach-O | 交叉编译，未在 Intel Mac 运行 |
| Windows amd64、arm64 | PE32+ | 交叉编译，未在 Windows 运行 |
| Linux amd64、arm64 | 静态 ELF | 交叉编译，未在 Linux 运行 |
| WebAssembly | JS 宿主、WASI Preview 1 | Node 运行，覆盖纯策略 |
| HarmonyOS | 可评估上述 WASM 路径 | 未编译 HAP，未在鸿蒙设备上测试 |

构建未进行分发证书签名、Apple 公证或商店打包。首次部署应使用可信源码自建，或核对交付包和摘要。Photoshop、Resolve 与 FFmpeg 不随包分发。

## 源码复现

在项目根目录执行。sh scripts/verify.sh 需要 Go、Node 和 Python 3。提供额外的 FFmpeg 绝对路径及包含 MCP SDK 的 Python 路径后启用媒体和 SDK 验证。脚本生成临时测试视频，不向网络请求素材。

```sh
go test -race ./...
go vet ./...
sh scripts/verify.sh
CREATIVE_FFMPEG=/absolute/path/to/ffmpeg CREATIVE_MCP_PYTHON=/absolute/path/to/python sh scripts/verify.sh
python3 scripts/check-review.py /absolute/path/to/chrome
python3 scripts/check-batch.py
python3 scripts/check-session.py --idle 600
go run ./cmd/checkbatch
go run ./cmd/checkbatch -w 6000 -h 4000 -n 4
go test -fuzz=FuzzRawPreview -fuzztime=10s -parallel=1 ./photo
go test -fuzz=FuzzJPEGOrientation -fuzztime=10s -parallel=1 ./photo
go test -fuzz=FuzzDecide -fuzztime=10s -parallel=1 ./runtime
python3 scripts/package.py
python3 scripts/check-package.py
```

scripts/build.ps1 提供 Windows 构建入口，尚未在 PowerShell 上执行。scripts/package.py 从 dist 读取六个桌面构建和两个策略模块，生成平台、策略、源码共八个压缩包以及 SHA256SUMS.txt。只打包白名单内的源码、文档、示例、插件和构建文件，不包含实际用户工作目录。

## 下一轮建议

1. 在一份可丢弃的 Photoshop 多图层测试文档上确认 UXP 加载、文档 ID、历史状态、合成预览和锐化副本。确认只读模式拒绝写入，副本未经授权不保存。
2. 在独立 Resolve 测试时间线上完成一次淡入参数写入、抓帧复核与恢复演练。若实际接口返回包装结构不同，保留原始回执并升级适配器。
3. 用真实相机样本建立按机型及格式的预览兼容性清单。由摄影师标注连拍组和入选图，测量误合并率及漏选率，再调整相似度与评分。
4. 在 Windows 和 Linux 设备运行同一套 CLI 与 MCP 验收，在鸿蒙设备验证 WebAssembly 宿主可行性。完成上述检查前避免承诺全平台可用。
