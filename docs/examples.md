# FFmpeg DSL 示例集

## 示例 1：最简单的视频截取

只保留原视频的前 10 秒，输出为 720p。

```yaml
version: "1.0"

assets:
  v1:
    type: video
    src: input.mp4

settings:
  resolution: 1280x720

sequence:
  - clip: v1
    in: 0
    out: 10

output:
  file: clip.mp4
  vcodec: libx264
  crf: 23
```

---

## 示例 2：多段拼接 + 转场

从同一视频截取两段，中间用 0.5 秒滑动转场连接。

```yaml
version: "1.0"

assets:
  v1:
    type: video
    src: input.mp4

settings:
  resolution: 1920x1080
  fps: 30

sequence:
  - clip: v1
    in: 0
    out: 5

  - clip: v1
    in: 30
    out: 40
    transition:
      type: slideleft
      duration: 0.5

output:
  file: merged.mp4
  vcodec: libx264
  preset: fast
```

---

## 示例 3：添加水印 Logo

右下角显示 logo，持续 10 秒。

```yaml
version: "1.0"

assets:
  v1:
    type: video
    src: input.mp4
  logo:
    type: image
    src: watermark.png

settings:
  resolution: 1920x1080

sequence:
  - clip: v1
    in: 0
    out: 30

overlays:
  - asset: logo
    x: "W-w-30"
    y: "H-h-30"
    from: 0
    to: 10
    scale: "200x-1"   # 宽200，高自动等比

output:
  file: watermarked.mp4
  vcodec: libx264
```

---

## 示例 4：绿幕抠像 + 背景替换

将绿幕视频抠像后叠加到背景视频上。

```yaml
version: "1.0"

assets:
  bg:
    type: video
    src: background.mp4
  green:
    type: video
    src: greenscreen.mp4

settings:
  resolution: 1920x1080

sequence:
  - clip: bg
    in: 0
    out: 15

overlays:
  - asset: green
    x: "(W-w)/2"
    y: "(H-h)/2"
    from: 0
    to: 15
    # overlay 素材本身先过 chromakey 滤镜（通过预处理素材或在 sequence 中处理）
    # 注意：当前版本建议预先用 ffmpeg 处理绿幕素材，或使用 chromakey 滤镜在素材中

output:
  file: composited.mp4
  vcodec: libx264
```

> 提示：若需对 overlay 素材本身应用 `chromakey`，可先将该素材作为独立 sequence 处理后再导出为中间文件，再作为 `image`/`video` 素材 overlay。

---

## 示例 5：配音 + 背景音乐混音

保留原视频音频，同时叠加背景音乐并降低音量。

```yaml
version: "1.0"

assets:
  v1:
    type: video
    src: input.mp4
  bgm:
    type: audio
    src: music.mp3

settings:
  resolution: 1920x1080

sequence:
  - clip: v1
    in: 0
    out: 20

audio:
  - asset: v1        # 提取原视频音轨
    volume: 1.0
  - asset: bgm       # 背景音乐
    volume: 0.2
    fade_in: 1.0
    fade_out: 2.0
    duration: 20

output:
  file: with_bgm.mp4
  vcodec: libx264
  acodec: aac
```

---

## 示例 6：批量生成横竖屏多版本

利用模板变量（配合外部文本替换工具如 `envsubst`）批量输出。

`template.vdl`：

```yaml
version: "1.0"

assets:
  v1:
    type: video
    src: ${VIDEO_SRC}

settings:
  resolution: ${RES}

sequence:
  - clip: v1
    in: 0
    out: 15

output:
  file: ${OUTPUT}
  vcodec: libx264
  crf: 23
```

渲染脚本：

```bash
# 输出横屏
export VIDEO_SRC=input.mp4 RES=1920x1080 OUTPUT=landscape.mp4
envsubst < template.vdl > job.vdl
ffmpegdsl job.vdl -y

# 输出竖屏
export VIDEO_SRC=input.mp4 RES=1080x1920 OUTPUT=portrait.mp4
envsubst < template.vdl > job.vdl
ffmpegdsl job.vdl -y
```

---

## 示例 7：复杂滤镜链

亮度、对比度、老照片风格 + 模糊。

```yaml
version: "1.0"

assets:
  v1:
    type: video
    src: input.mp4

settings:
  resolution: 1920x1080

sequence:
  - clip: v1
    in: 0
    out: 10
    filters:
      - brightness: 0.1
      - contrast: 1.2
      - sepia: null
      - blur: 1.5
      - fade_in: 0.5
      - fade_out: 0.5

output:
  file: styled.mp4
  vcodec: libx264
```

---

## 示例 8：多视频拼接（MV 风格）

将 3 个不同视频拼接，每段之间有转场。

```yaml
version: "1.0"

assets:
  a:
    type: video
    src: scene1.mp4
  b:
    type: video
    src: scene2.mp4
  c:
    type: video
    src: scene3.mp4

settings:
  resolution: 1920x1080
  fps: 30

sequence:
  - clip: a
    in: 0
    out: 5
    filters:
      - fade_in: 1.0

  - clip: b
    in: 0
    out: 5
    transition:
      type: dissolve
      duration: 1.0
    filters:
      - grayscale: null

  - clip: c
    in: 0
    out: 5
    transition:
      type: circlecrop
      duration: 0.8
    filters:
      - fade_out: 1.0

output:
  file: mv.mp4
  vcodec: libx264
  preset: fast
```

---

## 示例 9：倍速播放 + 倒放

```yaml
version: "1.0"

assets:
  v1:
    type: video
    src: input.mp4

settings:
  resolution: 1280x720

sequence:
  - clip: v1
    in: 0
    out: 10
    filters:
      - speed: 2.0        # 2倍速，实际时长变为 5 秒

  - clip: v1
    in: 20
    out: 30
    filters:
      - reverse: null     # 倒放

output:
  file: effects.mp4
  vcodec: libx264
```

> ⚠️ 使用 `speed` 的片段请避免使用 `transition`，因为时长变化会导致转场 offset 计算偏差。

---

## 示例 10：完整带货视频模板

典型的电商短视频结构：片头 + 产品展示 + 尾板。

```yaml
version: "1.0"

assets:
  intro:
    type: video
    src: intro.mp4
  product:
    type: video
    src: product.mp4
  endcard:
    type: video
    src: endcard.mp4
  bgm:
    type: audio
    src: upbeat.mp3
  logo:
    type: image
    src: brand_logo.png

settings:
  resolution: 1080x1920   # 竖屏 9:16
  fps: 30
  background: black

sequence:
  - clip: intro
    in: 0
    out: 3
    filters:
      - fade_in: 0.5

  - clip: product
    in: 0
    out: 10
    transition:
      type: wipeup
      duration: 0.5

  - clip: endcard
    in: 0
    out: 3
    transition:
      type: fade
      duration: 0.5
    filters:
      - fade_out: 0.5

overlays:
  - asset: logo
    x: "W-w-20"
    y: 20
    from: 0
    to: 16
    scale: "150x-1"

subtitles:
  - text: "限时特惠，立即下单！"
    from: 4
    to: 12
    x: "(w-text_w)/2"
    y: "h-150"
    style:
      fontfile: "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
      fontsize: "56"
      color: "red"

audio:
  - asset: bgm
    volume: 0.4
    fade_in: 1.0
    fade_out: 2.0
    duration: 16

output:
  file: ad_video.mp4
  vcodec: libx264
  crf: 23
  preset: fast
```
