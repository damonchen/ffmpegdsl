package translate

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// TTS 文本转语音接口
type TTS interface {
	Synthesize(text, language, voice, outputPath string) error
}

// EdgeTTSSynthesizer 调用 edge-tts 命令行
type EdgeTTSSynthesizer struct{}

func (e *EdgeTTSSynthesizer) Synthesize(text, language, voice, outputPath string) error {
	if voice == "" {
		voice = e.defaultVoice(language)
	}
	cmd := exec.Command("edge-tts",
		"--text", text,
		"--voice", voice,
		"--write-media", outputPath,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("edge-tts failed (please install with 'pip install edge-tts'): %w\n%s", err, string(out))
	}
	return nil
}

func (e *EdgeTTSSynthesizer) defaultVoice(lang string) string {
	switch lang {
	case "zh", "zh-CN", "zh-Hans":
		return "zh-CN-XiaoxiaoNeural"
	case "zh-TW", "zh-Hant":
		return "zh-TW-HsiaoChenNeural"
	case "en", "en-US":
		return "en-US-AriaNeural"
	case "en-GB":
		return "en-GB-SoniaNeural"
	case "ja":
		return "ja-JP-NanamiNeural"
	case "ko":
		return "ko-KR-SunHiNeural"
	case "fr":
		return "fr-FR-DeniseNeural"
	case "de":
		return "de-DE-KatjaNeural"
	case "es":
		return "es-ES-ElviraNeural"
	case "ru":
		return "ru-RU-SvetlanaNeural"
	default:
		return "en-US-AriaNeural"
	}
}

// CmdTTS 调用外部 TTS 命令
// 环境变量 TTS_CMD 指定命令模板，如 "my-tts --voice {{.VOICE}} --output {{.OUTPUT}}"
// 标准输入传入文本
type CmdTTS struct{}

func (c *CmdTTS) Synthesize(text, language, voice, outputPath string) error {
	cmdStr := os.Getenv("TTS_CMD")
	if cmdStr == "" {
		return fmt.Errorf("TTS_CMD not set, please set environment variable or install edge-tts")
	}
	cmdStr = strings.ReplaceAll(cmdStr, "{{.VOICE}}", voice)
	cmdStr = strings.ReplaceAll(cmdStr, "{{.OUTPUT}}", outputPath)
	cmdStr = strings.ReplaceAll(cmdStr, "{{.LANG}}", language)

	parts := strings.Fields(cmdStr)
	cmd := exec.Command(parts[0], parts[1:]...)
	cmd.Stdin = strings.NewReader(text)

	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("tts cmd failed: %w\n%s", err, string(out))
	}
	return nil
}

// BatchSynthesize 为所有片段生成 TTS 音频
func BatchSynthesize(p *Project, tts TTS, outputDir, language, voice string) error {
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return err
	}
	for i := range p.Segments {
		seg := &p.Segments[i]
		if seg.TranslatedText == "" {
			continue
		}
		filename := fmt.Sprintf("seg_%04d.wav", seg.ID)
		path := filepath.Join(outputDir, filename)
		if err := tts.Synthesize(seg.TranslatedText, language, voice, path); err != nil {
			return fmt.Errorf("segment %d tts failed: %w", seg.ID, err)
		}
		seg.TTSAudioFile = path
	}
	return nil
}
