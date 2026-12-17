# 架构与平台移植

## 边界

```text
MCP client / CLI
       │
       ▼
internal/agent ── internal/journal ── private work directory
       │
       ├── runtime.Route       provider + prerequisite + postcondition
       ├── runtime.Next        verdict + coverage + budget
       ├── photo.PlanReview    group comparison + image budget
       │
       ├── photo               JPEG, PNG, embedded RAW previews, XMP
       ├── video               bounded external FFmpeg decoding
       ├── bridge              Resolve MCP client, Photoshop folder bridge
       └── publishing          local drafts + release policy
```

CLI 和 MCP 服务共享宿主代码。Go 模块仅依赖标准库，不使用 cgo。策略模块不访问本地文件、网络、屏幕、鼠标和键盘。编辑器和编解码器均为可选宿主依赖。没有 API 密钥、遥测或后台云模型调用。当前模型路由只选择本地技术分析、Agent 视觉复核或人工复核，不在不同云服务商之间调度模型。

## 观察协议

| 级别 | 图像证据 | 时间线证据 |
|---|---|---|
| 1 Structured State | 元数据、哈希、文档历史 | 时间线、片段、参数 |
| 2 Single Screenshot | Photoshop 合成预览 | 单个指定帧 |
| 3 Sparse Observation | 有序联系表 | 指定步长的稀疏视频帧 |
| 4 Dense Observation | 1:1 局部裁切 | 连续解码区间 |
| 5 Realtime Interactive Stream | 窗口实时反馈与一次输入 | 同一控制协议 |

结构化动作与观察级别独立。内容检查只在 L1–L4 选择证据。明确失败重新规划，过期刷新，不足时在预算内提高取证密度。L5 只有目标动作缺少可用结构化能力、允许交互且持有可信实时流时才可进入。已确认未生效的 unsupported_no_effect 可以排除指定执行器。超时或返回结果未知只允许核对。

runtime.Control 负责模拟或未来的宿主接入。Stream.Acquire 独占指定目标，Next 提供带序号、时间和焦点的帧，Click 必须在宿主内再次核对目标与坐标空间，Release 释放输入。单次最多 8 步、20 秒，帧龄最多 500 ms。输入后需要新的可信反馈。当前只定义单点输入及测试流，没有上线原生屏幕采集、键鼠注入或实时模型。普通截图不会触发接管。

## 一致性与恢复

每个任务以私有工作目录下的 job-ID 为独占声明。intent.json 先记录操作、请求摘要和时间。产物使用排他创建，写入后按操作检查，最后记录 result.json。请求摘要不匹配返回冲突，重复同一请求回放记录。日志只保存请求摘要，非完整可重放脚本。任务清单引用源文件 SHA-256 和预览 SHA-256。

- 同一 MCP 会话串行处理命令，允许额外一批后台照片扫描。退出会话将请求取消未完成的后台批次。状态查询不会自动恢复任务。
- 进程中断后已存在的任务目录不会被直接覆盖。读取不到有效回执或无法判断外部副作用时，返回 in_flight_or_unknown。崩溃可能留下部分产物。后台取消不会自动清除文件。
- 本地排他创建只能防同一工作目录内同 ID 重派。不同进程使用不同工作目录、用户自行改动应用、外部平台返回不确定结果等都可能打破一致性。需要独占宿主操作，不能宣称分布式恰好一次。
- 发布授权属于可信宿主，模型不能自行签发。内容指纹用于绑定内容，不能替代认证。发布策略测试中的 grant 仅用于演示。

## 原生与可移植构建

```sh
go test ./...
go vet ./...
sh scripts/build.sh
node scripts/check-wasm.mjs
node scripts/check-wasi.mjs
```

构建脚本生成 macOS、Windows、Linux 各 amd64 与 arm64 的独立程序。需要 Go 1.24 或更新版本。Windows 本地构建可运行 go build -o dist/creative.exe ./cmd/creative。运行时不依赖 Go、Python 或 Node。可选 FFmpeg、Photoshop 和 Resolve 各自的安装条件仍独立成立。

### 鸿蒙与其他非原生宿主

可移植交付物是策略核心和 JSON 契约，未提供鸿蒙应用包。优先在目标设备验证以下路径之一。

1. **WASI Preview 1**。policy-wasi.wasm 从标准输入读取一次 decision.json 或 observation.json，从标准输出写一条 JSON。无需预打开用户目录。可对照 scripts/check-wasi.mjs 验证导入表与标准流。
2. **JS + WebAssembly**。policy.wasm 使用对应 Go 工具链的 wasm_exec.js。在具备 WebAssembly、文本编码、计时、随机数等宿主能力的环境中加载，调用 globalThis.creativeDecide(JSON.stringify(request)) 并解析返回值。见 scripts/check-wasm.mjs。不是通用裸 WASM ABI。
3. **异机执行**。若设备不支持上述环境，可在桌面运行 Runtime，设备只做任务编排和复核。此版只提供 stdio，跨机链路、身份认证、设备授权和文件传输尚未实现。不要把工作目录或应用桥直接暴露到公网。

以上路径均未在 HarmonyOS 真机或模拟器上验证。实际设备还需适配本地文件选择器、权限、编解码器、窗口机制及可用的编辑器。移动端即使能运行策略，也不会因此具备 Photoshop 或 Resolve 的桌面接口。

## 增加适配器

先在 runtime/policy.go 添加语义操作、优先级、验收级别与副作用。再在 bridge 或独立包实现宿主探测、目标重读和回执。工具仅在可信启动配置允许时注册。写操作通过 journal.Store.Run 绑定参数与任务 ID。提交后丢失回执须包装 journal.ErrUnknown。新增测试至少覆盖默认关闭、错误目标、无副作用失败、回执丢失、重复请求和证据不足。
