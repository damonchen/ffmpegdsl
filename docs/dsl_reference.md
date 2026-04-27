# FFmpeg DSL 参考手册

## 文件格式

FFmpeg DSL 文件使用 **YAML** 格式，扩展名建议为 `.vdl`。

## 顶层结构

```yaml
version: "1.0"              # DSL 版本，当前必须为 "1.0"

assets:                     # 素材库（必填）
  ...

settings:                   # 全局设置（可选）
  ...

sequence:                   # 主视频序列（必填，至少一个 clip）
  ...

overlays:                   # 叠加层（可选）
  ...

subtitles:                  # 字幕/文字（可选）
  ...

audio:                      # 音轨混合（可选）
  ...

output:                     # 输出配置（必填）
  ...
```

---

## 1. assets（素材库）

定义所有输入素材。每个素材需要一个唯一 ID，后续通过 ID 引用。

```yaml
assets:
  intro:
    type: video
    src: intro.mp4

  bgm:
    type: audio
    src: background.mp3

  logo:
    type: image
    src: logo.png

  sub:
    type: subtitle
    src: subtitle.srt
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `type` | string | `video` / `audio` / `image` / `subtitle` |
| `src` | string | 文件路径（相对或绝对路径） |

### 模板变量（动态值）

DSL 支持 Go 的 `text/template` 语法，可在脚本中引用环境变量：

```yaml
subtitles:
  - text: "{{.VIDEO_TITLE}}"
    from: 0
    to: 5
    x: "(w-text_w)/2"
    y: "h-100"
```

渲染时通过环境变量注入：

```bash
export VIDEO_TITLE="My Video"
ffmpegdsl template.vdl
```

> 如果模板解析失败（如语法错误），程序会自动回退到原始 YAML 解析，避免普通脚本被意外破坏。

---

## 2. settings（全局设置）

```yaml
settings:
  resolution: 1920x1080    # 输出分辨率，格式 "WxH"
  fps: 30                  # 输出帧率
  background: black        # 填充背景色（当素材比例不一致时）
```

| 字段 | 默认值 | 说明 |
|------|--------|------|
| `resolution` | `1920x1080` | 所有视频统一缩放到此分辨率 |
| `fps` | `30` | 统一帧率，防止 concat/xfade 失败 |
| `background` | `black` | pad 填充颜色 |

---

## 3. sequence（主视频序列）

按顺序拼接的视频片段，支持滤镜和转场。

```yaml
sequence:
  - clip: intro
    in: 0
    out: 5
    filters:
      - fade_in: 1.0
      - fade_out: 1.0

  - clip: main
    in: 10
    out: 30
    transition:
      type: fade
      duration: 1.0
    filters:
      - blur: 2.0
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `clip` | string | 是 | 引用的素材 ID |
| `in` | float | 是 | 在素材中的入点（秒） |
| `out` | float | 是 | 在素材中的出点（秒），必须大于 `in` |
| `transition` | object | 否 | 与前一个片段之间的转场 |
| `filters` | list | 否 | 视频滤镜链（按顺序应用） |

### 3.1 transition（转场）

| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `type` | string | `fade` | 转场类型（见下表） |
| `duration` | float | `0.5` | 转场持续时间（秒） |

支持的 `type`：

| 名称 | 效果 |
|------|------|
| `fade` / `crossfade` | 淡入淡出 |
| `dissolve` | 溶解 |
| `wipeleft` / `wiperight` / `wipeup` / `wipedown` | 擦除 |
| `slideleft` / `slideright` / `slideup` / `slidedown` | 滑动 |
| `circlecrop` | 圆形收缩 |
| `pixelize` | 像素化 |
| `fadewhite` / `fadeblack` | 闪白/闪黑 |

> 底层映射到 FFmpeg 的 `xfade` 滤镜，需要 FFmpeg 4.4+。

### 3.2 filters（视频滤镜）

每个 filter 是一个单键对象：`filter_name: parameter`。

```yaml
filters:
  - scale: 1920x1080
  - crop: 800:600:100:100
  - fade_in: 1.0
  - fade_out: 1.0
  - blur: 2.0
  - brightness: 0.1
  - contrast: 1.2
  - saturation: 1.5
  - grayscale: null
  - sepia: null
  - hflip: null
  - vflip: null
  - rotate: 90
  - speed: 2.0
  - reverse: null
  - lut: vintage
  - chromakey: "00FF00:0.2"
  - subtitle: sub
```

| 滤镜 | 参数类型 | 说明 |
|------|----------|------|
| `scale` | string | 缩放，如 `1920x1080` |
| `crop` | string | 裁剪，格式 `w:h:x:y` |
| `fade_in` | float | 从开头淡入，持续秒数 |
| `fade_out` | float | 从结尾淡出，持续秒数 |
| `blur` | float | 高斯模糊强度（sigma） |
| `brightness` | float | 亮度调整（-1.0 ~ 1.0，默认 0） |
| `contrast` | float | 对比度（默认 1.0） |
| `saturation` | float | 饱和度（默认 1.0） |
| `grayscale` | null | 去色 |
| `sepia` | null | 老照片/棕褐色调 |
| `hflip` / `vflip` | null | 水平/垂直翻转 |
| `rotate` | float | 旋转角度（度） |
| `speed` | float | 倍速播放（如 `2.0` 表示两倍速） |
| `reverse` | null | 倒放 |
| `lut` | string | 颜色预设：`vintage`, `cinematic` 等 |
| `chromakey` | string | 抠像，格式 `"color:similarity"` |
| `subtitle` | string | 加载外部字幕文件，支持 asset ID 或直接路径 |
| `fade` | string | 原始 fade 参数，如 `t=in:st=0:d=1` |
| `eq` | string | 原始 eq 参数 |

> ⚠️ 注意：`speed` 会改变片段实际时长，但与 `transition` 混用时可能导致转场 offset 计算偏差。建议对使用了 `speed` 的片段避免使用 `transition`。

---

## 4. overlays（画中画/图片叠加）

将图片或视频叠加到主序列之上。

```yaml
overlays:
  - asset: logo
    x: "W-w-20"
    y: 20
    from: 0
    to: 30
    scale: "200x100"
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `asset` | string | 是 | 素材 ID（`image` 或 `video`） |
| `x` | string | 是 | X 坐标，支持 FFmpeg 表达式如 `W-w-20` |
| `y` | string | 是 | Y 坐标，支持 FFmpeg 表达式如 `(H-h)/2` |
| `from` | float | 是 | 开始显示时间（秒，基于最终时间轴） |
| `to` | float | 是 | 结束显示时间（秒） |
| `scale` | string | 否 | 先缩放 overlay 素材，如 `200x100` |

> `x`/`y` 支持 FFmpeg 的 overlay 表达式：
> - `W`, `H`：主视频宽高
> - `w`, `h`：overlay 素材宽高
> - 例如居中：`(W-w)/2`, `(H-h)/2`

---

## 5. subtitles（字幕/文字叠加）

使用 `drawtext` 滤镜叠加动态文字。

```yaml
subtitles:
  - text: "Hello World"
    from: 1
    to: 5
    x: "(w-text_w)/2"
    y: "h-100"
    style:
      fontfile: "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
      fontsize: "48"
      color: "white"
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `text` | string | 是 | 显示文本 |
| `from` | float | 是 | 开始时间（秒） |
| `to` | float | 是 | 结束时间（秒） |
| `x` | string | 是 | X 坐标表达式 |
| `y` | string | 是 | Y 坐标表达式 |
| `style.fontfile` | string | 否 | 字体文件路径（系统相关） |
| `style.fontsize` | string | 否 | 字号，默认 `24` |
| `style.color` | string | 否 | 字体颜色，默认 `white` |

> 在 Linux 上常用字体路径：
> - DejaVu: `/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf`
> - Windows: `C:/Windows/Fonts/arial.ttf`

---

## 6. translate（音视频翻译）

一键将视频中的语音翻译为目标语言并替换音轨。**声明式配置**，执行时自动完成：提取音频 → 语音识别 → 翻译 → TTS → 合并 → 嵌入视频。

```yaml
translate:
  enabled: true
  source_lang: zh
  target_lang: en
  voice: en-US-AriaNeural
  model: small
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `enabled` | bool | 是 | 是否启用翻译流水线 |
| `source_lang` | string | 否 | 源语言（如 `zh`, `en`, `ja`） |
| `target_lang` | string | 否 | 目标语言 |
| `voice` | string | 否 | TTS 音色，如 `zh-CN-XiaoxiaoNeural` |
| `model` | string | 否 | Whisper 模型：`tiny`/`base`/`small`/`medium`/`large`，默认 `small` |
| `engine` | string | 否 | 识别引擎：`whisper`（默认）或 `srt` |
| `segments` | string | 否 | 已有的 segments JSON 路径，提供则跳过识别和翻译 |
| `output_audio` | string | 否 | 保留最终音频到指定路径 |

### 环境依赖

- **语音识别**：安装 OpenAI Whisper
  ```bash
  pip install -U openai-whisper
  ```
- **TTS**：安装 edge-tts（免费）
  ```bash
  pip install edge-tts
  ```
- **翻译**：默认使用 EchoTranslator（复制原文）。接入真实翻译引擎需设置环境变量：
  ```bash
  export TRANSLATE_CMD="my-translate --sl {{.SL}} --tl {{.TL}}"
  ```

### 使用已有字幕（跳过识别）

如果你已有字幕文件，可以直接导入：

```yaml
translate:
  enabled: true
  source_lang: zh
  target_lang: en
  engine: srt
  segments: subtitle.srt
```

### 完整示例

```yaml
version: "1.0"

assets:
  input:
    type: video
    src: input.mp4

settings:
  resolution: 1920x1080

translate:
  enabled: true
  source_lang: zh
  target_lang: en
  voice: en-US-AriaNeural
  model: small

sequence:
  - clip: input
    in: 0
    out: 60

output:
  file: output_en.mp4
  vcodec: libx264
  crf: 23
```

执行后，`output_en.mp4` 的视频画面不变，语音已替换为英文配音。

> **注意**：启用 `translate` 后，程序会自动覆盖 `audio` 配置，使用翻译后的音频作为唯一音轨。如果你需要保留背景音乐，请关闭 `translate.enabled`，手动使用 `audio-translate` 工具分步处理。

---

## 7. audio（音轨混合）

支持多音轨混音、音量调节、淡入淡出。

```yaml
audio:
  - asset: bgm
    volume: 0.3
    fade_in: 2.0
    fade_out: 3.0
    offset: 0
    duration: 30

  - asset: v1
    volume: 1.0
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `asset` | string | 是 | 素材 ID（`audio` 或 `video`） |
| `volume` | float | 否 | 音量倍数（`0.5` = 50%），默认 `1.0` |
| `fade_in` | float | 否 | 淡入时长（秒） |
| `fade_out` | float | 否 | 淡出时长（秒） |
| `offset` | float | 否 | 从素材的什么时间开始取（秒） |
| `duration` | float | 否 | 取多长时间的音频（秒） |

> 多条音轨会自动通过 `amix` 混合。若只配置了一条音轨，则直接映射，不经过 `amix`。

---

## 7. output（输出配置）

```yaml
output:
  file: output.mp4
  vcodec: libx264
  acodec: aac
  crf: 23
  preset: fast
  pix_fmt: yuv420p
  bitrate: "5M"
```

| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `file` | string | 必填 | 输出文件路径 |
| `vcodec` | string | `libx264` | 视频编码器 |
| `acodec` | string | `aac` | 音频编码器（有音轨时） |
| `crf` | int | 无 | CRF 质量值（x264/x265） |
| `preset` | string | 无 | 编码预设（`ultrafast` ~ `veryslow`） |
| `pix_fmt` | string | `yuv420p` | 像素格式 |
| `bitrate` | string | 无 | 视频码率，如 `5M` |
| `hwaccel` | string | 无 | 硬件加速：`nvenc`/`cuda`、`qsv`/`intel`、`amf`/`amd`、`videotoolbox` |

---

## 完整示例

```yaml
version: "1.0"

assets:
  v1: { type: video, src: input.mp4 }
  bgm: { type: audio, src: music.mp3 }
  logo: { type: image, src: logo.png }

settings:
  resolution: 1920x1080
  fps: 30

sequence:
  - clip: v1
    in: 0
    out: 10
    filters:
      - fade_in: 1.0
      - fade_out: 1.0

  - clip: v1
    in: 20
    out: 40
    transition:
      type: fade
      duration: 1.0

overlays:
  - asset: logo
    x: "W-w-20"
    y: 20
    from: 0
    to: 30

subtitles:
  - text: "Powered by FFmpeg DSL"
    from: 2
    to: 8
    x: "(w-text_w)/2"
    y: "h-80"
    style:
      fontfile: "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
      fontsize: "36"
      color: "yellow"

audio:
  - asset: bgm
    volume: 0.3
    fade_in: 2.0
    duration: 30

output:
  file: final.mp4
  vcodec: libx264
  crf: 23
  preset: fast
```
