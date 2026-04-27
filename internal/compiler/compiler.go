package compiler

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"ffmpegdsl/internal/parser"
)

// StreamInfo 记录每个ffmpeg输入的流标签
type StreamInfo struct {
	InputIndex int
	VLabel     string
	ALabel     string
}

// FilterComplexBuilder 用于构建filter_complex字符串
type FilterComplexBuilder struct {
	parts  []string
	nextID int
}

// NextLabel 生成下一个流标签
func (b *FilterComplexBuilder) NextLabel(prefix string) string {
	id := b.nextID
	b.nextID++
	return fmt.Sprintf("[%s%d]", prefix, id)
}

// Add 添加一个filter片段
func (b *FilterComplexBuilder) Add(inputs []string, filter string, outputs []string) {
	in := strings.Join(inputs, "")
	out := strings.Join(outputs, "")
	b.parts = append(b.parts, fmt.Sprintf("%s%s%s", in, filter, out))
}

// String 返回完整的filter_complex字符串
func (b *FilterComplexBuilder) String() string {
	return strings.Join(b.parts, ";")
}

// ClipOutput 记录一个剪辑片段的输出标签和时长
type ClipOutput struct {
	Label    string
	Duration float64
}

// audioClipInfo 记录默认音频序列中每个 clip 的信息
type audioClipInfo struct {
	hasAudio bool
	aLabel   string
	in       float64
	out      float64
	duration float64
}

// Compile 将Project编译为ffmpeg命令行参数
// snapshot=true 时不生成音频流（用于单帧截图）
func Compile(p *parser.Project, snapshot bool) ([]string, error) {
	var inputs []string
	streamMap := make(map[string]StreamInfo)

	// 1. 构建ffmpeg输入参数 (-i)，并为每个输入分配流标签
	// 按 asset ID 字母序排序，确保命令可预测
	var assetIDs []string
	for id := range p.Assets {
		assetIDs = append(assetIDs, id)
	}
	sort.Strings(assetIDs)
	idx := 0
	for _, id := range assetIDs {
		asset := p.Assets[id]
		inputs = append(inputs, "-i", asset.Src)
		si := StreamInfo{InputIndex: idx}
		switch asset.Type {
		case "video":
			si.VLabel = fmt.Sprintf("[%d:v]", idx)
			if hasAudioStream(asset.Src) {
				si.ALabel = fmt.Sprintf("[%d:a]", idx)
			}
		case "image":
			si.VLabel = fmt.Sprintf("[%d:v]", idx)
		case "audio":
			si.ALabel = fmt.Sprintf("[%d:a]", idx)
		}
		streamMap[id] = si
		idx++
	}

	// 2. 解析目标分辨率
	targetRes := p.Settings.Resolution
	if targetRes == "" {
		targetRes = "1920x1080"
	}
	targetW, targetH, err := parseResolution(targetRes)
	if err != nil {
		return nil, err
	}
	targetFPS := p.Settings.FPS
	if targetFPS == 0 {
		targetFPS = 30
	}

	builder := &FilterComplexBuilder{}

	// 3. 构建视频序列
	var clipOutputs []ClipOutput
	var audioClipInfos []audioClipInfo // 默认音频序列信息（暂存，后续统一生成）
	for i, clip := range p.Sequence {
		asset, ok := p.Assets[clip.Asset]
		if !ok {
			return nil, fmt.Errorf("unknown asset: %s", clip.Asset)
		}
		if asset.Type != "video" && asset.Type != "image" {
			return nil, fmt.Errorf("sequence clip must be video/image asset: %s", clip.Asset)
		}

		si := streamMap[clip.Asset]
		inLabel := si.VLabel
		duration := clip.Out - clip.In

		// 收集默认音频序列信息（暂不生成filter，避免无音频时产生孤立节点）
		if asset.Type == "video" && si.ALabel != "" {
			audioClipInfos = append(audioClipInfos, audioClipInfo{
				hasAudio: true,
				aLabel:   si.ALabel,
				in:       clip.In,
				out:      clip.Out,
			})
		} else {
			audioClipInfos = append(audioClipInfos, audioClipInfo{
				hasAudio: false,
				duration: duration,
			})
		}

		// trim + setpts 重置时间戳
		trimLabel := builder.NextLabel("trim")
		builder.Add([]string{inLabel},
			fmt.Sprintf("trim=start=%.3f:end=%.3f,setpts=PTS-STARTPTS", clip.In, clip.Out),
			[]string{trimLabel})

		// 统一分辨率与帧率（concat/xfade要求一致）
		scaledLabel := builder.NextLabel("scaled")
		bg := p.Settings.Background
		if bg == "" {
			bg = "black"
		}
		builder.Add([]string{trimLabel},
			fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:%s,fps=%.3f",
				targetW, targetH, targetW, targetH, bg, targetFPS),
			[]string{scaledLabel})

		// 应用用户滤镜
		currentLabel := scaledLabel
		for _, f := range clip.Filters {
			for name, val := range f {
				nextLabel := builder.NextLabel("fx")
				filterStr, err := buildFilter(name, val, duration, targetW, targetH, p.Assets)
				if err != nil {
					return nil, fmt.Errorf("clip[%d] filter %s: %w", i, name, err)
				}
				builder.Add([]string{currentLabel}, filterStr, []string{nextLabel})
				currentLabel = nextLabel
			}
		}

		clipOutputs = append(clipOutputs, ClipOutput{
			Label:    currentLabel,
			Duration: duration,
		})
	}

	if len(clipOutputs) == 0 {
		return nil, fmt.Errorf("no video clips in sequence")
	}

	// 生成默认音频序列filter（仅在存在真实音频且非截图模式时）
	var audioClipLabels []string
	hasRealAudio := false
	for _, ac := range audioClipInfos {
		if ac.hasAudio {
			hasRealAudio = true
			break
		}
	}
	if !snapshot && hasRealAudio {
		for _, ac := range audioClipInfos {
			if ac.hasAudio {
				aTrimLabel := builder.NextLabel("atrim")
				builder.Add([]string{ac.aLabel},
					fmt.Sprintf("atrim=start=%.3f:end=%.3f,asetpts=PTS-STARTPTS", ac.in, ac.out),
					[]string{aTrimLabel})
				aFmtLabel := builder.NextLabel("afmt")
				builder.Add([]string{aTrimLabel},
					"aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo",
					[]string{aFmtLabel})
				audioClipLabels = append(audioClipLabels, aFmtLabel)
			} else {
				nullLabel := builder.NextLabel("anull")
				builder.Add([]string{},
					fmt.Sprintf("anullsrc=r=44100:cl=stereo,atrim=duration=%.3f,asetpts=PTS-STARTPTS", ac.duration),
					[]string{nullLabel})
				nullFmtLabel := builder.NextLabel("afmt")
				builder.Add([]string{nullLabel},
					"aformat=sample_fmts=fltp:sample_rates=44100:channel_layouts=stereo",
					[]string{nullFmtLabel})
				audioClipLabels = append(audioClipLabels, nullFmtLabel)
			}
		}
	}

	// 4. 拼接片段（N路concat + xfade 转场）
	useDefaultAudio := !snapshot && len(p.Audio) == 0 && hasRealAudio

	type segmentGroup struct {
		startIdx int
		endIdx   int
		vLabels  []string
		aLabels  []string
		duration float64
	}

	var groups []segmentGroup
	start := 0
	groupDuration := clipOutputs[0].Duration

	for i := 1; i < len(clipOutputs); i++ {
		if p.Sequence[i].Transition != nil {
			var aLabels []string
			if useDefaultAudio {
				aLabels = audioClipLabels[start:i]
			}
			groups = append(groups, segmentGroup{
				startIdx: start,
				endIdx:   i - 1,
				vLabels:  extractLabels(clipOutputs[start:i]),
				aLabels:  aLabels,
				duration: groupDuration,
			})
			start = i
			groupDuration = clipOutputs[i].Duration
		} else {
			groupDuration += clipOutputs[i].Duration
		}
	}
	var aLabels []string
	if useDefaultAudio {
		aLabels = audioClipLabels[start:]
	}
	groups = append(groups, segmentGroup{
		startIdx: start,
		endIdx:   len(clipOutputs) - 1,
		vLabels:  extractLabels(clipOutputs[start:]),
		aLabels:  aLabels,
		duration: groupDuration,
	})

	// 处理每组：单片段直接传递，多片段 N 路 concat
	var groupVOutputs []string
	var groupAOutputs []string

	for _, g := range groups {
		if len(g.vLabels) == 1 {
			groupVOutputs = append(groupVOutputs, g.vLabels[0])
			if len(g.aLabels) > 0 {
				groupAOutputs = append(groupAOutputs, g.aLabels[0])
			}
		} else {
			vOut := builder.NextLabel("gconcat")
			groupVOutputs = append(groupVOutputs, vOut)

			if len(g.aLabels) > 0 && len(g.aLabels) == len(g.vLabels) {
				aOut := builder.NextLabel("gconcat")
				groupAOutputs = append(groupAOutputs, aOut)
				var concatInputs []string
				for i := 0; i < len(g.vLabels); i++ {
					concatInputs = append(concatInputs, g.vLabels[i])
					concatInputs = append(concatInputs, g.aLabels[i])
				}
				builder.Add(concatInputs,
					fmt.Sprintf("concat=n=%d:v=1:a=1", len(g.vLabels)),
					[]string{vOut, aOut})
			} else {
				builder.Add(g.vLabels,
					fmt.Sprintf("concat=n=%d:v=1:a=0", len(g.vLabels)),
					[]string{vOut})
			}
		}
	}

	// 组间 xfade / acrossfade
	videoLabel := groupVOutputs[0]
	var audioLabel string
	if len(groupAOutputs) > 0 {
		audioLabel = groupAOutputs[0]
	}
	totalDuration := groups[0].duration

	for i := 1; i < len(groupVOutputs); i++ {
		trans := p.Sequence[groups[i].startIdx].Transition
		ttype := normalizeTransitionType(trans.Type)
		if trans.Duration <= 0 {
			trans.Duration = 0.5
		}
		offset := totalDuration - trans.Duration
		if offset < 0 {
			offset = 0
		}

		// video xfade
		nextV := builder.NextLabel("trans")
		builder.Add([]string{videoLabel, groupVOutputs[i]},
			fmt.Sprintf("xfade=transition=%s:duration=%.3f:offset=%.3f", ttype, trans.Duration, offset),
			[]string{nextV})
		videoLabel = nextV

		// audio acrossfade
		if useDefaultAudio && audioLabel != "" && len(groupAOutputs) > i {
			nextA := builder.NextLabel("afade")
			builder.Add([]string{audioLabel, groupAOutputs[i]},
				fmt.Sprintf("acrossfade=d=%.3f", trans.Duration),
				[]string{nextA})
			audioLabel = nextA
		}

		totalDuration = totalDuration + groups[i].duration - trans.Duration
	}

	// 5. Overlays 叠加
	for _, ov := range p.Overlays {
		if _, ok := p.Assets[ov.Asset]; !ok {
			return nil, fmt.Errorf("unknown overlay asset: %s", ov.Asset)
		}
		si := streamMap[ov.Asset]
		ovLabel := si.VLabel
		if ovLabel == "" {
			return nil, fmt.Errorf("overlay asset %s has no video stream", ov.Asset)
		}

		// 如果有scale要求，先缩放overlay
		if ov.Scale != "" {
			nextLabel := builder.NextLabel("ovscaled")
			builder.Add([]string{ovLabel}, fmt.Sprintf("scale=%s", ov.Scale), []string{nextLabel})
			ovLabel = nextLabel
		}

		nextLabel := builder.NextLabel("ov")
		enable := fmt.Sprintf("enable='between(t\\,%.3f\\,%.3f)'", ov.From, ov.To)
		builder.Add([]string{videoLabel, ovLabel},
			fmt.Sprintf("overlay=x=%s:y=%s:%s", ov.X, ov.Y, enable),
			[]string{nextLabel})
		videoLabel = nextLabel
	}

	// 6. Subtitles / 文字叠加
	for _, sub := range p.Subtitles {
		nextLabel := builder.NextLabel("sub")
		fontfile := sub.Style["fontfile"]
		if fontfile == "" {
			fontfile = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
		}
		fontsize := sub.Style["fontsize"]
		if fontsize == "" {
			fontsize = "24"
		}
		color := sub.Style["color"]
		if color == "" {
			color = "white"
		}
		enable := fmt.Sprintf("enable='between(t\\,%.3f\\,%.3f)'", sub.From, sub.To)
		builder.Add([]string{videoLabel},
			fmt.Sprintf("drawtext=text='%s':x=%s:y=%s:fontfile=%s:fontsize=%s:fontcolor=%s:%s",
				escapeText(sub.Text), sub.X, sub.Y, fontfile, fontsize, color, enable),
			[]string{nextLabel})
		videoLabel = nextLabel
	}

	// 7. 音频处理（用户显式配置时覆盖默认音频跟随，snapshot 模式跳过）
	if !snapshot && len(p.Audio) > 0 {
		var audioLabels []string
		for _, at := range p.Audio {
			si := streamMap[at.Asset]
			alabel := si.ALabel
			if alabel == "" {
				return nil, fmt.Errorf("audio asset %s has no audio stream", at.Asset)
			}

			current := alabel
			// 时间裁剪
			if at.Duration > 0 {
				next := builder.NextLabel("atrim")
				builder.Add([]string{current},
					fmt.Sprintf("atrim=start=%.3f:end=%.3f,asetpts=PTS-STARTPTS", at.Offset, at.Offset+at.Duration),
					[]string{next})
				current = next
			} else if at.Offset > 0 {
				next := builder.NextLabel("atrim")
				builder.Add([]string{current},
					fmt.Sprintf("atrim=start=%.3f,asetpts=PTS-STARTPTS", at.Offset),
					[]string{next})
				current = next
			}

			// 音量
			if at.Volume > 0 && at.Volume != 1.0 {
				next := builder.NextLabel("avol")
				builder.Add([]string{current}, fmt.Sprintf("volume=%.3f", at.Volume), []string{next})
				current = next
			}

			// 淡入
			if at.FadeIn > 0 {
				next := builder.NextLabel("afade")
				builder.Add([]string{current}, fmt.Sprintf("afade=t=in:st=0:d=%.3f", at.FadeIn), []string{next})
				current = next
			}

			// 淡出
			if at.FadeOut > 0 {
				next := builder.NextLabel("afade")
				fadeStart := 0.0
				if at.Duration > 0 {
					fadeStart = at.Duration - at.FadeOut
					if fadeStart < 0 {
						fadeStart = 0
					}
				}
				builder.Add([]string{current},
					fmt.Sprintf("afade=t=out:st=%.3f:d=%.3f", fadeStart, at.FadeOut),
					[]string{next})
				current = next
			}

			audioLabels = append(audioLabels, current)
		}

		if len(audioLabels) == 1 {
			audioLabel = audioLabels[0]
		} else if len(audioLabels) > 1 {
			nextLabel := builder.NextLabel("amix")
			builder.Add(audioLabels,
				fmt.Sprintf("amix=inputs=%d:duration=longest", len(audioLabels)),
				[]string{nextLabel})
			audioLabel = nextLabel
		}
	}

	// 8. 组装最终ffmpeg参数
	args := []string{}
	args = append(args, inputs...)
	args = append(args, "-filter_complex", builder.String())
	args = append(args, "-map", videoLabel)
	if audioLabel != "" {
		args = append(args, "-map", audioLabel)
	} else {
		args = append(args, "-an")
	}

	// 输出编码选项
	if isImageFormat(p.Output.File) {
		// 图片输出（截图模式）：简化参数，提升 JPEG 质量
		args = append(args, "-q:v", "2")
	} else {
		vcodec := p.Output.VCodec
		if p.Output.HWAccel != "" {
			switch p.Output.HWAccel {
			case "nvenc", "cuda":
				vcodec = "h264_nvenc"
			case "qsv", "intel":
				vcodec = "h264_qsv"
			case "amf", "amd":
				vcodec = "h264_amf"
			case "videotoolbox":
				vcodec = "h264_videotoolbox"
			}
		}
		if vcodec == "" {
			vcodec = "libx264"
		}
		args = append(args, "-c:v", vcodec)

		if audioLabel != "" {
			acodec := p.Output.ACodec
			if acodec == "" {
				acodec = "aac"
			}
			args = append(args, "-c:a", acodec)
		}

		if p.Output.CRF > 0 {
			args = append(args, "-crf", fmt.Sprintf("%d", p.Output.CRF))
		}
		if p.Output.Preset != "" {
			args = append(args, "-preset", p.Output.Preset)
		}
		if p.Output.PixFmt != "" {
			args = append(args, "-pix_fmt", p.Output.PixFmt)
		} else {
			args = append(args, "-pix_fmt", "yuv420p")
		}
		if p.Output.Bitrate != "" {
			args = append(args, "-b:v", p.Output.Bitrate)
		}
	}

	args = append(args, p.Output.File)
	return args, nil
}

// buildFilter 将DSL滤镜映射为ffmpeg filter字符串
func buildFilter(name string, val interface{}, clipDuration float64, w, h int, assets map[string]parser.Asset) (string, error) {
	switch name {
	case "scale":
		return fmt.Sprintf("scale=%s", parser.ToString(val)), nil
	case "crop":
		return fmt.Sprintf("crop=%s", parser.ToString(val)), nil
	case "fade_in":
		d := parser.ToFloat(val)
		return fmt.Sprintf("fade=t=in:st=0:d=%.3f", d), nil
	case "fade_out":
		d := parser.ToFloat(val)
		start := clipDuration - d
		if start < 0 {
			start = 0
		}
		return fmt.Sprintf("fade=t=out:st=%.3f:d=%.3f", start, d), nil
	case "blur":
		d := parser.ToFloat(val)
		return fmt.Sprintf("gblur=sigma=%.2f", d), nil
	case "brightness":
		v := parser.ToFloat(val)
		return fmt.Sprintf("eq=brightness=%.2f", v), nil
	case "contrast":
		v := parser.ToFloat(val)
		return fmt.Sprintf("eq=contrast=%.2f", v), nil
	case "saturation":
		v := parser.ToFloat(val)
		return fmt.Sprintf("eq=saturation=%.2f", v), nil
	case "grayscale":
		return "hue=s=0", nil
	case "sepia":
		return "colorchannelmixer=.393:.769:.189:0:.349:.686:.168:0:.272:.534:.131", nil
	case "hflip":
		return "hflip", nil
	case "vflip":
		return "vflip", nil
	case "rotate":
		v := parser.ToFloat(val)
		return fmt.Sprintf("rotate=%.2f*PI/180", v), nil
	case "speed":
		v := parser.ToFloat(val)
		return fmt.Sprintf("setpts=PTS/%.3f", v), nil
	case "reverse":
		return "reverse", nil
	case "lut":
		v := parser.ToString(val)
		switch v {
		case "vintage":
			return "curves=preset=vintage", nil
		case "cinematic":
			return "eq=contrast=1.2:saturation=1.1", nil
		default:
			return fmt.Sprintf("curves=preset=%s", v), nil
		}
	case "chromakey":
		v := parser.ToString(val)
		parts := strings.SplitN(v, ":", 2)
		if len(parts) != 2 {
			return "", fmt.Errorf("chromakey expects color:similarity")
		}
		return fmt.Sprintf("chromakey=%s:%s", parts[0], parts[1]), nil
	case "fade":
		// 通用fade，用户指定完整参数，例如 "t=in:st=0:d=1"
		return fmt.Sprintf("fade=%s", parser.ToString(val)), nil
	case "eq":
		return fmt.Sprintf("eq=%s", parser.ToString(val)), nil
	case "colorbalance":
		return fmt.Sprintf("colorbalance=%s", parser.ToString(val)), nil
	case "subtitle":
		v := parser.ToString(val)
		if asset, ok := assets[v]; ok && asset.Type == "subtitle" {
			return fmt.Sprintf("subtitles=%s", asset.Src), nil
		}
		return fmt.Sprintf("subtitles=%s", v), nil
	default:
		return "", fmt.Errorf("unknown filter: %s", name)
	}
}

// parseResolution 解析分辨率字符串 1920x1080 -> (1920, 1080)
func parseResolution(res string) (int, int, error) {
	var w, h int
	_, err := fmt.Sscanf(res, "%dx%d", &w, &h)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid resolution format: %s (expected WxH)", res)
	}
	return w, h, nil
}

// normalizeTransitionType 统一转场名称
func normalizeTransitionType(t string) string {
	switch t {
	case "crossfade":
		return "fade"
	case "wipeleft", "wiperight", "wipeup", "wipedown",
		"slideleft", "slideright", "slideup", "slidedown",
		"circlecrop", "circleclose", "circleopen",
		"rectcrop", "diagtl", "diagtr", "diagbl", "diagbr",
		"hlslice", "hrslice", "vuslice", "vdslice",
		"fadegrays", "fadewhite", "fadeblack",
		"wipebl", "wipetl",
		"pixelize", "dissolve":
		return t
	default:
		return "fade"
	}
}

// escapeText 对drawtext中的文本做简单转义
func escapeText(s string) string {
	// 将单引号替换为特殊序列（ffmpeg drawtext支持）
	s = strings.ReplaceAll(s, "'", "\\'\"")
	return s
}

// hasAudioStream 用 ffprobe 检查文件是否包含音频流
func hasAudioStream(path string) bool {
	cmd := exec.Command("ffprobe",
		"-v", "error",
		"-select_streams", "a",
		"-show_entries", "stream=codec_type",
		"-of", "csv=p=0",
		path,
	)
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == "audio"
}

// extractLabels 从 ClipOutput 切片中提取标签
func extractLabels(clips []ClipOutput) []string {
	labels := make([]string, len(clips))
	for i, c := range clips {
		labels[i] = c.Label
	}
	return labels
}

// isImageFormat 判断输出路径是否为图片格式
func isImageFormat(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".bmp", ".webp":
		return true
	}
	return false
}
