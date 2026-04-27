package translate

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// AssembleOptions 音频组装选项
type AssembleOptions struct {
	SampleRate int
	Channels   int
}

// AssembleAudio 按时间轴将 TTS 音频片段合并为完整音频
func AssembleAudio(p *Project, outputPath string, opts AssembleOptions) error {
	if opts.SampleRate == 0 {
		opts.SampleRate = 44100
	}
	if opts.Channels == 0 {
		opts.Channels = 2
	}

	var validSegs []Segment
	for _, seg := range p.Segments {
		if seg.TTSAudioFile != "" {
			if _, err := os.Stat(seg.TTSAudioFile); err == nil {
				validSegs = append(validSegs, seg)
			}
		}
	}

	if len(validSegs) == 0 {
		return fmt.Errorf("no valid tts audio segments to assemble")
	}

	// 构建 ffmpeg 命令
	var inputs []string
	var filters []string

	for i, seg := range validSegs {
		inputs = append(inputs, "-i", seg.TTSAudioFile)
		inputLabel := fmt.Sprintf("[%d:a]", i)
		duration := seg.Duration()
		delayMs := int(seg.Start * 1000)

		// 构建 filter 链
		current := inputLabel

		// 速度调整
		if seg.SpeedRatio > 0 && seg.SpeedRatio != 1.0 {
			speedLabel := fmt.Sprintf("[spd%d]", i)
			atempo := buildAtempoFilter(seg.SpeedRatio)
			filters = append(filters, fmt.Sprintf("%s%s%s", current, atempo, speedLabel))
			current = speedLabel
		}

		// 时长截断（不超过原始 segment 时长）
		if duration > 0 {
			trimLabel := fmt.Sprintf("[trm%d]", i)
			filters = append(filters, fmt.Sprintf("%satrim=duration=%.3f%s", current, duration, trimLabel))
			current = trimLabel
		}

		// 延迟到时间轴位置
		delayLabel := fmt.Sprintf("[dly%d]", i)
		filters = append(filters, fmt.Sprintf("%sadelay=%d|%d%s", current, delayMs, delayMs, delayLabel))
		current = delayLabel

		filters = append(filters, current) // 收集最终标签用于 amix
	}

	// amix 混合所有音频
	var mixInputs []string
	for i := range validSegs {
		mixInputs = append(mixInputs, fmt.Sprintf("[dly%d]", i))
	}
	mixFilter := fmt.Sprintf("%samix=inputs=%d:duration=longest[outa]", strings.Join(mixInputs, ""), len(validSegs))
	filters = append(filters, mixFilter)

	args := []string{"-y"}
	args = append(args, inputs...)
	args = append(args, "-filter_complex", strings.Join(filters, ";"))
	args = append(args, "-map", "[outa]")
	args = append(args, "-acodec", "pcm_s16le", "-ar", fmt.Sprintf("%d", opts.SampleRate), "-ac", fmt.Sprintf("%d", opts.Channels))
	args = append(args, outputPath)

	cmd := exec.Command("ffmpeg", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg assemble failed: %w\n%s", err, string(out))
	}
	return nil
}

// buildAtempoFilter 构建 atempo filter 链（支持 >2.0 和 <0.5）
func buildAtempoFilter(ratio float64) string {
	if ratio <= 0 {
		ratio = 1.0
	}
	// atempo 范围 [0.5, 2.0]
	var parts []string
	r := ratio
	for r > 2.0 {
		parts = append(parts, "atempo=2.0")
		r /= 2.0
	}
	for r < 0.5 {
		parts = append(parts, "atempo=0.5")
		r /= 0.5
	}
	parts = append(parts, fmt.Sprintf("atempo=%.4f", r))
	return strings.Join(parts, ",")
}
