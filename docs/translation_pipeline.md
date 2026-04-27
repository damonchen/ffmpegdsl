# 音频翻译工作流（Audio Translate Pipeline）

`audio-translate` 是一个独立的命令行工具，用于将视频中的语音提取、翻译并替换为目标语言的语音。整个流程使用 **JSON 作为中间格式**，支持人工校对和时间轴调整。

## 工作流概览

```
视频文件
    ↓  extract        ffmpeg 提取音频
音频文件 (wav)
    ↓  transcribe     语音识别（Whisper / SRT 导入）
JSON 文本 + 时间轴
    ↓  translate      翻译（可人工编辑 JSON）
翻译后 JSON
    ↓  synthesize     TTS 生成音频片段
音频片段目录
    ↓  assemble       按时间轴合并为完整音频
最终音频 (wav)
    ↓  ffmpegdsl      嵌入原视频
输出视频
```

## 快速开始

### 1. 提取音频

```bash
audio-translate extract -i input.mp4 -o audio.wav
```

### 2. 语音识别

**方式 A：使用 Whisper（推荐）**

需要先安装 OpenAI Whisper：
```bash
pip install -U openai-whisper
```

然后执行：
```bash
audio-translate transcribe -i audio.wav -o segments.json --lang zh --model small
```

> `--model` 可选：`tiny`, `base`, `small`, `medium`, `large`

**方式 B：从已有字幕导入（跳过识别）**

如果你有 `.srt` 字幕文件，可以直接导入：
```bash
audio-translate transcribe -i subtitle.srt -o segments.json --engine srt
```

### 3. 人工校对（可选）

生成的 `segments.json` 格式如下：

```json
{
  "version": "1.0",
  "source_language": "zh",
  "target_language": "",
  "segments": [
    {
      "id": 1,
      "start": 0.0,
      "end": 3.5,
      "source_text": "你好世界",
      "translated_text": "",
      "speaker": "",
      "tts_audio_file": "",
      "speed_ratio": 1.0
    }
  ]
}
```

你可以直接编辑 JSON：
- **调整时间轴**：修改 `start` / `end`
- **修正识别文本**：修改 `source_text`
- **拆分/合并片段**：增删数组元素

### 4. 翻译

```bash
audio-translate translate -i segments.json -o segments_en.json --tl en
```

> 默认使用 **EchoTranslator**（直接复制原文）。要接入真实翻译引擎，请设置环境变量 `TRANSLATE_CMD`：
>
> ```bash
> export TRANSLATE_CMD="my-translate --sl zh --tl en"
> ```
>
> 该命令需满足：
> - 标准输入接收 JSON 字符串数组 `["text1", "text2"]`
> - 标准输出返回 JSON 字符串数组 `["trans1", "trans2"]`

### 5. 文本转语音（TTS）

**方式 A：使用 edge-tts（推荐，免费）**

```bash
pip install edge-tts
audio-translate synthesize -i segments_en.json -o tts/ --lang en --voice en-US-AriaNeural
```

常用音色：
- 中文：`zh-CN-XiaoxiaoNeural`
- 英文：`en-US-AriaNeural`
- 日文：`ja-JP-NanamiNeural`

**方式 B：自定义 TTS 命令**

```bash
export TTS_CMD="my-tts --voice {{.VOICE}} --output {{.OUTPUT}}"
audio-translate synthesize -i segments_en.json -o tts/ --lang en
```

该命令需满足：
- 通过标准输入接收待合成文本
- 将音频写入 `--output` 指定的路径

### 6. 合并音频

```bash
audio-translate assemble -i segments_en.json -o final_audio.wav
```

组装逻辑：
- 每个 TTS 片段通过 `adelay` 延迟到对应时间轴位置
- 如果 TTS 音频超过原始 segment 时长，自动用 `atrim` 截断
- 如果设置了 `speed_ratio`，先通过 `atempo` 调整语速再合并
- 最终通过 `amix` 混合为完整音频

### 7. 嵌入视频（ffmpegdsl）

在 ffmpegdsl 脚本中引用翻译后的音频：

```yaml
version: "1.0"

assets:
  v1:
    type: video
    src: input.mp4
  new_audio:
    type: audio
    src: final_audio.wav

sequence:
  - clip: v1
    in: 0
    out: 30

audio:
  - asset: new_audio
    volume: 1.0

output:
  file: output_translated.mp4
  vcodec: libx264
  acodec: aac
```

```bash
ffmpegdsl translate.vdl
```

---

## 一键流水线

如果不需要中间校对，可以直接用 `pipeline` 子命令一键完成：

```bash
audio-translate pipeline -i input.mp4 -o final_audio.wav --sl zh --tl en --voice zh-CN-XiaoxiaoNeural
```

这会依次执行：extract → transcribe → translate → synthesize → assemble，输出最终音频。

> **注意**：pipeline 会在临时目录工作，完成后自动清理。中间 JSON 文件路径会在命令输出中打印。

---

## JSON 字段详解

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | int | 片段序号 |
| `start` | float | 开始时间（秒） |
| `end` | float | 结束时间（秒） |
| `source_text` | string | 原始语音文本 |
| `translated_text` | string | 翻译后文本 |
| `speaker` | string | 说话人标识（可选） |
| `tts_audio_file` | string | TTS 生成的音频路径（由 synthesize 填充） |
| `speed_ratio` | float | 语速倍率（默认 1.0）。>1.0 加速，<1.0 减速 |

### 时间轴调整示例

如果翻译后文本比原文长，TTS 音频可能超出原时间段。你可以：

1. **手动调整时间轴**：编辑 JSON，将后续片段的 `start` / `end` 后移
2. **设置 speed_ratio**：让 TTS 音频压缩语速以适应原时长

```json
{
  "id": 1,
  "start": 0,
  "end": 3.5,
  "source_text": "你好",
  "translated_text": "Hello world",
  "speed_ratio": 1.2
}
```

`speed_ratio=1.2` 表示 TTS 音频将以 1.2 倍速播放，从而缩短时长。
