package translate

import (
	"fmt"
	"os"
	"path/filepath"
)

// PipelineConfig 控制翻译工作流的全局配置
type PipelineConfig struct {
	SourceLang   string // 源语言
	TargetLang   string // 目标语言
	Voice        string // TTS 音色
	Model        string // Whisper 模型
	Engine       string // whisper / srt
	SegmentsPath string // 若提供，直接加载已有 JSON，跳过识别和翻译
	OutputAudio  string // 最终音频输出路径（空则使用临时路径）
}

// RunPipeline 执行完整的音频翻译流水线
// 返回：(最终音频路径, 清理函数, 错误)
// 调用方应在 ffmpeg 执行完毕后调用 cleanup()
func RunPipeline(videoPath string, cfg PipelineConfig) (string, func(), error) {
	workDir, err := os.MkdirTemp("", "ffmpegdsl-translate-*")
	if err != nil {
		return "", nil, fmt.Errorf("create work dir failed: %w", err)
	}

	base := filepath.Base(videoPath)
	base = base[:len(base)-len(filepath.Ext(base))]

	audioPath := filepath.Join(workDir, base+".wav")
	jsonPath := filepath.Join(workDir, base+".json")
	ttsDir := filepath.Join(workDir, "tts")

	var finalAudio string
	if cfg.OutputAudio != "" {
		finalAudio = cfg.OutputAudio
	} else {
		finalAudio = filepath.Join(workDir, base+"_translated.wav")
	}

	cleanup := func() {
		// 如果用户指定了输出路径，保留工作目录中的 segments.json
		if cfg.OutputAudio == "" {
			os.RemoveAll(workDir)
		}
	}

	// 1. 提取音频
	fmt.Println("[translate] Step 1/5: 提取音频...")
	if err := ExtractAudio(videoPath, audioPath); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("extract audio failed: %w", err)
	}

	var proj *Project

	// 如果用户提供了已有 segments JSON，直接加载
	if cfg.SegmentsPath != "" {
		fmt.Printf("[translate] 加载已有 segments: %s\n", cfg.SegmentsPath)
		proj, err = LoadProject(cfg.SegmentsPath)
		if err != nil {
			cleanup()
			return "", nil, fmt.Errorf("load segments failed: %w", err)
		}
	} else {
		// 2. 语音识别
		fmt.Println("[translate] Step 2/5: 语音识别...")
		var segs []Segment
		if cfg.Engine == "srt" {
			segs, err = ImportFromSRT(audioPath)
		} else {
			transcriber := &WhisperTranscriber{Model: cfg.Model}
			if transcriber.Model == "" {
				transcriber.Model = "small"
			}
			segs, err = transcriber.Transcribe(audioPath, cfg.SourceLang)
		}
		if err != nil {
			cleanup()
			return "", nil, fmt.Errorf("transcribe failed: %w", err)
		}
		proj = &Project{
			Version:        "1.0",
			SourceLanguage: cfg.SourceLang,
			TargetLanguage: cfg.TargetLang,
			Segments:       segs,
		}
		if err := SaveProject(jsonPath, proj); err != nil {
			cleanup()
			return "", nil, fmt.Errorf("save segments failed: %w", err)
		}
		fmt.Printf("[translate] 中间 JSON 已保存: %s\n", jsonPath)

		// 3. 翻译
		fmt.Println("[translate] Step 3/5: 翻译文本...")
		translator := &CmdTranslator{}
		if err := BatchTranslate(proj, translator); err != nil {
			cleanup()
			return "", nil, fmt.Errorf("translate failed: %w", err)
		}
		if err := SaveProject(jsonPath, proj); err != nil {
			cleanup()
			return "", nil, fmt.Errorf("save translated segments failed: %w", err)
		}
	}

	// 确保目标语言一致
	if cfg.TargetLang != "" {
		proj.TargetLanguage = cfg.TargetLang
	}

	// 4. TTS
	fmt.Println("[translate] Step 4/5: 文本转语音...")
	var tts TTS = &EdgeTTSSynthesizer{}
	if os.Getenv("TTS_CMD") != "" {
		tts = &CmdTTS{}
	}
	lang := cfg.TargetLang
	if lang == "" {
		lang = proj.TargetLanguage
	}
	if err := BatchSynthesize(proj, tts, ttsDir, lang, cfg.Voice); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("synthesize failed: %w", err)
	}

	// 5. 组装音频
	fmt.Println("[translate] Step 5/5: 合并音频...")
	if err := AssembleAudio(proj, finalAudio, AssembleOptions{}); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("assemble failed: %w", err)
	}

	fmt.Printf("[translate] 完成: %s\n", finalAudio)
	if cfg.OutputAudio == "" {
		fmt.Printf("[translate] 中间 JSON: %s\n", jsonPath)
	}
	return finalAudio, cleanup, nil
}
