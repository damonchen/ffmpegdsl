package parser

import (
	"fmt"
	"strconv"
)

// Project 是DSL的顶层结构
type Project struct {
	Version   string            `yaml:"version"`
	Assets    map[string]Asset  `yaml:"assets"`
	Settings  Settings          `yaml:"settings"`
	Sequence  []SequenceClip    `yaml:"sequence"`
	Overlays  []Overlay         `yaml:"overlays"`
	Subtitles []Subtitle        `yaml:"subtitles"`
	Audio     []AudioTrack      `yaml:"audio"`
	Translate *TranslateConfig  `yaml:"translate,omitempty"`
	Output    OutputConfig      `yaml:"output"`
}

// Asset 定义输入素材
type Asset struct {
	Type string `yaml:"type"` // video, audio, image
	Src  string `yaml:"src"`
}

// Settings 全局设置
type Settings struct {
	Resolution string  `yaml:"resolution"`
	FPS        float64 `yaml:"fps"`
	Background string  `yaml:"background"`
}

// SequenceClip 视频序列中的一个片段
type SequenceClip struct {
	Asset      string                   `yaml:"clip"`
	In         float64                  `yaml:"in"`
	Out        float64                  `yaml:"out"`
	Transition *Transition              `yaml:"transition,omitempty"`
	Filters    []map[string]interface{} `yaml:"filters"`
}

// Transition 转场效果
type Transition struct {
	Type     string  `yaml:"type"`
	Duration float64 `yaml:"duration"`
}

// Overlay 画中画/图片叠加
type Overlay struct {
	Asset string  `yaml:"asset"`
	X     string  `yaml:"x"`
	Y     string  `yaml:"y"`
	From  float64 `yaml:"from"`
	To    float64 `yaml:"to"`
	Scale string  `yaml:"scale,omitempty"`
}

// Subtitle 字幕/文字叠加
type Subtitle struct {
	Text  string            `yaml:"text"`
	From  float64           `yaml:"from"`
	To    float64           `yaml:"to"`
	X     string            `yaml:"x"`
	Y     string            `yaml:"y"`
	Style map[string]string `yaml:"style"`
}

// AudioTrack 音轨混音配置
type AudioTrack struct {
	Asset    string  `yaml:"asset"`
	Volume   float64 `yaml:"volume"`
	FadeIn   float64 `yaml:"fade_in"`
	FadeOut  float64 `yaml:"fade_out"`
	Offset   float64 `yaml:"offset"`
	Duration float64 `yaml:"duration"`
}

// TranslateConfig 音视频翻译配置
type TranslateConfig struct {
	Enabled      bool   `yaml:"enabled"`
	SourceLang   string `yaml:"source_lang"`
	TargetLang   string `yaml:"target_lang"`
	Voice        string `yaml:"voice"`
	Model        string `yaml:"model"`
	Engine       string `yaml:"engine"`
	SegmentsPath string `yaml:"segments"`
	OutputAudio  string `yaml:"output_audio"`
}

// OutputConfig 输出配置
type OutputConfig struct {
	File    string `yaml:"file"`
	VCodec  string `yaml:"vcodec"`
	ACodec  string `yaml:"acodec"`
	CRF     int    `yaml:"crf"`
	Preset  string `yaml:"preset"`
	PixFmt  string `yaml:"pix_fmt"`
	Bitrate string `yaml:"bitrate"`
	HWAccel string `yaml:"hwaccel"`
}

// Validate 校验项目配置
func (p *Project) Validate() error {
	if p.Output.File == "" {
		return fmt.Errorf("output.file is required")
	}
	for id, a := range p.Assets {
		if a.Type == "" || a.Src == "" {
			return fmt.Errorf("asset %s must have type and src", id)
		}
		if a.Type != "video" && a.Type != "audio" && a.Type != "image" && a.Type != "subtitle" {
			return fmt.Errorf("asset %s type must be video/audio/image/subtitle", id)
		}
	}
	for i, c := range p.Sequence {
		if c.Asset == "" {
			return fmt.Errorf("sequence[%d] missing clip asset", i)
		}
		if _, ok := p.Assets[c.Asset]; !ok {
			return fmt.Errorf("sequence[%d] references unknown asset %s", i, c.Asset)
		}
		if c.Out <= c.In {
			return fmt.Errorf("sequence[%d] out (%.3f) must be greater than in (%.3f)", i, c.Out, c.In)
		}
	}
	for i, o := range p.Overlays {
		if _, ok := p.Assets[o.Asset]; !ok {
			return fmt.Errorf("overlay[%d] references unknown asset %s", i, o.Asset)
		}
	}
	for i, a := range p.Audio {
		if _, ok := p.Assets[a.Asset]; !ok {
			return fmt.Errorf("audio[%d] references unknown asset %s", i, a.Asset)
		}
	}
	return nil
}

// ToString 将interface{}转为字符串
func ToString(v interface{}) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return val
	case int:
		return strconv.Itoa(val)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(val)
	default:
		return fmt.Sprintf("%v", val)
	}
}

// ToFloat 将interface{}转为float64
func ToFloat(v interface{}) float64 {
	if v == nil {
		return 0
	}
	switch val := v.(type) {
	case float64:
		return val
	case int:
		return float64(val)
	case string:
		f, _ := strconv.ParseFloat(val, 64)
		return f
	default:
		return 0
	}
}
