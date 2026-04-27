# 架构设计

## 总体架构

```
+------------+     +------------+     +-------------------+     +-----------+     +-----------+
|  .vdl DSL  | --> |   Parser   | --> |  Translate        | --> | Compiler  | --> | Executor  |
|  (YAML)    |     | (YAML->AST)|     |  Pipeline         |     | (filter)  |     | (ffmpeg)  |
+------------+     +------------+     +-------------------+     +-----------+     +-----------+
```

## 模块职责

### 1. Parser（解析器）

**位置**：`internal/parser/`

- 读取 `.vdl` 文件（YAML）
- 反序列化为 Go 结构体（`Project`）
- 执行基础校验：素材存在性、时间合法性、类型匹配

核心数据结构：

```go
type Project struct {
    Version   string
    Assets    map[string]Asset
    Settings  Settings
    Sequence  []SequenceClip
    Overlays  []Overlay
    Subtitles []Subtitle
    Audio     []AudioTrack
    Output    OutputConfig
}
```

### 2. Compiler（编译器）

**位置**：`internal/compiler/`

将声明式的 DSL AST 编译为过程式的 FFmpeg filter graph。

#### 编译步骤

1. **输入映射**：按字母序为每个 asset 分配 `-i` 输入参数和流标签 `[N:v]` / `[N:a]`；通过 `ffprobe` 检测视频是否含音频
2. **音视频翻译**（可选）：若 DSL 中 `translate.enabled=true`，执行完整翻译流水线，生成目标语言音频并注入为音轨
3. **序列裁剪**：每个 clip 生成 `trim` + `setpts` + `scale/pad/fps` 标准化
4. **滤镜链**：按顺序附加用户指定的滤镜（fade, blur, eq, subtitle 等）
5. **拼接/转场**：
   - 连续无转场 clips 分组，批量 `concat=n=N:v=1:a=1`（音视频同步）
   - 组间有转场：`xfade=transition=TYPE:duration=D:offset=O`（视频） + `acrossfade=d=D`（音频）
   - 截图模式跳过所有音频节点
5. **叠加层**：`overlay=x=X:y=Y:enable='between(t,T1,T2)'`
6. **字幕**：`drawtext=...:enable='between(t,T1,T2)'`
7. **音频处理**：`atrim` / `volume` / `afade` / `amix`
8. **输出映射**：`-map [vfinal] -map [afinal]` + 编码参数

#### Stream 自动命名

编译器内部维护一个自增计数器，为每个 filter 输出生成唯一标签：

```
[trim0] -> [scaled1] -> [fx2] -> [trans3] -> [ov4] -> [sub5]
```

用户无需关心这些标签。

#### 关键设计决策

| 问题 | 决策 | 原因 |
|------|------|------|
| 统一分辨率 | 每个 clip 后强制 `scale+pad` | `concat` / `xfade` 要求输入分辨率一致 |
| 统一帧率 | 每个 clip 后强制 `fps` | 防止不同素材帧率不一致导致转场失败 |
| 无音频默认 | 不自动提取视频原声 | 明确分离视频序列和音频轨道，避免意外行为 |
| N 路 concat | 连续无转场 clips 批量 `concat=n=N:v=1:a=1` | 已支持，音视频同步拼接 |

### 3. Executor（执行器）

**位置**：`cmd/ffmpegdsl/main.go`

- 调用 `parser.Parse` 解析脚本
- 调用 `compiler.Compile` 生成 `[]string` 参数列表
- 使用 `os/exec` 启动 FFmpeg 子进程
- 将 stdout/stderr 透传，用户可直接看到 FFmpeg 编码进度

## FFmpeg 依赖

- **版本要求**：FFmpeg 4.4+（`xfade` 滤镜需要）
- **必需组件**：libx264, aac, drawtext（需要 fontconfig / 指定 fontfile）

## 已知限制与扩展方向

### 当前限制

1. **concat 未做 N 路优化**：连续无转场片段会生成多级 `concat=n=2`，而非单级 `concat=n=N`
2. **speed + transition 冲突**：`speed` 改变实际时长后，`xfade` 的 offset 计算仍基于原始时长
3. **overlay 素材无自动 trim**：视频素材作为 overlay 时，不会自动裁剪时间范围
4. **音频 duration 推断**：`afade=out` 需要用户显式指定 `duration`，否则 fade 起始点可能不准
5. **单字幕字体路径**：`drawtext` 的 `fontfile` 依赖系统路径，跨平台需用户自行指定

### 未来扩展

| 特性 | 实现思路 |
|------|----------|
| ~~N 路 concat~~ | ✅ 已支持：音视频同步批量 `concat=n=N:v=1:a=1` |
| ~~模板变量~~ | ✅ 已支持：Parser 前 `text/template` 预处理，环境变量注入 |
| ~~轨道音频~~ | ✅ 已支持：默认自动从 sequence clips 提取并同步拼接音频 |
| ~~内置字幕文件~~ | ✅ 已支持：`subtitle` asset + `subtitles` filter |
| ~~GPU 编码~~ | ✅ 已支持：`output.hwaccel` 自动映射硬件编码器 |
| ~~预览/截图~~ | ✅ 已支持：`--snapshot TIME` 单帧截图输出 JPG |
| 轨道音频（显式） | 从 sequence clips 提取并按视频时间轴严格拼接（与默认自动跟随互补） |
| 更多滤镜 | 支持 FFmpeg 原生 filter 透传，如 `freezedetect`, `showspectrumpic` 等 |
| 批量渲染队列 | 基于 Redis / 本地队列的批量任务调度 |

## 文件结构

```
src/
├── cmd/ffmpegdsl/main.go          # CLI 入口
├── internal/
│   ├── parser/
│   │   ├── types.go               # AST 结构体
│   │   └── parser.go              # YAML 解析
│   └── compiler/
│       └── compiler.go            # Filter Graph 生成器
├── docs/
│   ├── README.md                  # 快速开始
│   ├── dsl_reference.md           # DSL 完整参考
│   ├── examples.md                # 示例集
│   └── architecture.md            # 本文件
├── examples/
│   ├── demo.vdl                   # 完整演示
│   ├── simple_concat.vdl          # 简单拼接
│   └── test*.vdl                  # 单元测试脚本
├── go.mod
└── go.sum
```
