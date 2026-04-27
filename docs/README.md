# FFmpeg DSL

一个基于 FFmpeg 的声明式视频剪辑 DSL（领域特定语言），以及对应的 Go 命令行解释器。你只需要编写一个简单的 `.vdl` 脚本，即可自动化完成视频剪辑、转场、滤镜、叠加、字幕、混音和渲染输出。

## 核心特性

- **声明式 YAML 语法**：比直接写 FFmpeg 命令简单 10 倍
- **自动化 Pipeline**：解析 → 编译 → 执行，一键出片
- **丰富特效支持**：trim、scale、crop、blur、fade、转场（xfade）、LUT、chroma key、文字、图片叠加、外部字幕文件等
- **多音轨混音**：支持音量调节、淡入淡出、多轨混合；未配置音频时**自动跟随视频原声**
- **N 路批量拼接**：连续无转场片段自动合并为单级 `concat`，减少 filter 节点
- **模板变量**：通过 `text/template` 和环境变量实现动态脚本
- **GPU 加速**：一键切换 NVENC / QSV / AMF / VideoToolbox 硬件编码
- **单帧截图**：`--snapshot` 快速预览任意时间点的画面
- **音视频翻译**：声明式 `translate` 配置，一键完成语音翻译与配音替换
- **零外部运行时依赖**：只需安装 FFmpeg，单个二进制文件即可运行

## 快速开始

### 1. 安装

需要：
- [FFmpeg](https://ffmpeg.org/download.html) 已安装并在 PATH 中（建议 4.4+）
- Go 1.21+（如需从源码编译）

```bash
# 从源码编译
go build -o ffmpegdsl ./cmd/ffmpegdsl

# 或者安装到 $GOPATH/bin
go install ./cmd/ffmpegdsl
```

### 2. 编写你的第一个剪辑脚本

创建 `hello.vdl`：

```yaml
version: "1.0"

assets:
  input:
    type: video
    src: input.mp4

settings:
  resolution: 1920x1080
  fps: 30

sequence:
  - clip: input
    in: 0
    out: 10
    filters:
      - fade_in: 1.0
      - fade_out: 1.0

output:
  file: hello.mp4
  vcodec: libx264
  crf: 23
```

### 3. 执行渲染

```bash
ffmpegdsl hello.vdl
```

### 音视频翻译示例

```yaml
version: "1.0"

assets:
  input:
    type: video
    src: input.mp4

translate:
  enabled: true
  source_lang: zh
  target_lang: en
  voice: en-US-AriaNeural

sequence:
  - clip: input
    in: 0
    out: 60

output:
  file: output_en.mp4
```

```bash
ffmpegdsl translate.vdl
```

程序会自动生成并执行对应的 FFmpeg `filter_complex` 命令，输出最终视频。

## 命令行用法

```bash
ffmpegdsl <script.vdl> [options] [extra ffmpeg args...]
```

| 选项 | 说明 |
|------|------|
| `-n` | **不覆盖**已存在的输出文件 |
| `--snapshot TIME` | 在指定时间（秒）截取单帧，输出为 JPG 预览 |
| `extra args` | 额外的 FFmpeg 全局参数，会追加到命令末尾 |

> **默认行为**：不加任何选项时，会自动覆盖已存在的输出文件（相当于 ffmpeg 的 `-y`）。

### 截图预览示例

```bash
# 在第 5 秒处截取一帧，输出为 hello.jpg
ffmpegdsl hello.vdl --snapshot 5.0
```

### 模板变量示例

```bash
export VIDEO_TITLE="Hello World"
ffmpegdsl template.vdl
```

`template.vdl` 中可以使用 `{{.VIDEO_TITLE}}`：

```yaml
subtitles:
  - text: "{{.VIDEO_TITLE}}"
    from: 0
    to: 5
    x: "(w-text_w)/2"
    y: "h-100"
```

## 目录结构

```
.
├── cmd/ffmpegdsl/         # 命令行入口
├── internal/
│   ├── parser/            # DSL 解析器 (YAML + text/template)
│   └── compiler/          # FFmpeg 编译器 (AST → filter_complex)
├── docs/                  # 文档
├── examples/              # 示例脚本
└── go.mod
```

## 设计理念

FFmpeg 的 `filter_complex` 极其强大，但手写极易出错：
- 流标签管理繁琐 `[v0][v1]xfade=...`
- 时间轴计算容易出错（offset、duration、transition 重叠）
- 分辨率/帧率不一致导致 concat/xfade 失败

FFmpeg DSL 将这些问题抽象掉：
1. **统一画布**：所有素材自动缩放到目标分辨率，帧率统一
2. **时间轴拼接**：只需写 `in`/`out`，转场自动生成正确的 xfade offset
3. **流自动命名**：无需手写 `[v0]` `[v1]`，编译器自动管理 DAG
4. **N 路批量拼接**：连续无转场片段自动合并为 `concat=n=N`，减少中间节点

## 下一步

- [DSL 完整参考](./dsl_reference.md)
- [更多示例](./examples.md)
- [架构与扩展设计](./architecture.md)
