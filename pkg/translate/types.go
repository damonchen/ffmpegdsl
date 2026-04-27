package translate

// Project 是音频翻译工作流的中间表示（JSON格式）
type Project struct {
	Version        string    `json:"version"`
	SourceLanguage string    `json:"source_language"`
	TargetLanguage string    `json:"target_language"`
	Segments       []Segment `json:"segments"`
}

// Segment 表示一个带时间轴的语音片段
type Segment struct {
	ID             int     `json:"id"`
	Start          float64 `json:"start"`
	End            float64 `json:"end"`
	SourceText     string  `json:"source_text"`
	TranslatedText string  `json:"translated_text"`
	Speaker        string  `json:"speaker,omitempty"`
	TTSAudioFile   string  `json:"tts_audio_file,omitempty"`
	SpeedRatio     float64 `json:"speed_ratio,omitempty"`
}

// Duration 返回片段原始时长
func (s Segment) Duration() float64 {
	d := s.End - s.Start
	if d < 0 {
		return 0
	}
	return d
}

// AdjustedEnd 返回考虑速度调整后的结束时间
func (s Segment) AdjustedEnd() float64 {
	if s.SpeedRatio <= 0 {
		return s.End
	}
	dur := s.Duration()
	adjDur := dur / s.SpeedRatio
	return s.Start + adjDur
}
