package translate

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Transcriber 语音识别接口
type Transcriber interface {
	Transcribe(audioPath string, language string) ([]Segment, error)
}

// WhisperTranscriber 调用 whisper 命令行进行语音识别
type WhisperTranscriber struct {
	Model string // tiny/base/small/medium/large
}

// Transcribe 执行语音识别，返回带时间轴的文本片段
func (w *WhisperTranscriber) Transcribe(audioPath, language string) ([]Segment, error) {
	if w.Model == "" {
		w.Model = "small"
	}

	outDir := filepath.Dir(audioPath)
	base := strings.TrimSuffix(filepath.Base(audioPath), filepath.Ext(audioPath))
	jsonPath := filepath.Join(outDir, base+".json")

	// 调用 whisper CLI
	// 注意：这里假设用户已安装 openai-whisper 或兼容的 whisper 命令
	cmd := exec.Command("whisper", audioPath,
		"--model", w.Model,
		"--language", language,
		"--output_format", "json",
		"--output_dir", outDir,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("whisper failed (please ensure 'whisper' is installed): %w\n%s", err, string(out))
	}

	data, err := os.ReadFile(jsonPath)
	if err != nil {
		return nil, fmt.Errorf("read whisper output failed: %w", err)
	}

	var result struct {
		Segments []struct {
			ID    int     `json:"id"`
			Start float64 `json:"start"`
			End   float64 `json:"end"`
			Text  string  `json:"text"`
		} `json:"segments"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("parse whisper json failed: %w", err)
	}

	var segs []Segment
	for _, s := range result.Segments {
		segs = append(segs, Segment{
			ID:         s.ID,
			Start:      s.Start,
			End:        s.End,
			SourceText: strings.TrimSpace(s.Text),
		})
	}
	return segs, nil
}

// ImportFromSRT 从 SRT 字幕文件导入片段（支持 UTF-8/UTF-16 BOM）
func ImportFromSRT(path string) ([]Segment, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// 处理 UTF-16 LE BOM
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		u16s := make([]uint16, (len(data)-2)/2)
		for i := 0; i < len(u16s); i++ {
			u16s[i] = uint16(data[2+i*2]) | uint16(data[2+i*2+1])<<8
		}
		data = []byte(string(utf16.Decode(u16s)))
	} else if len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF {
		// UTF-16 BE
		u16s := make([]uint16, (len(data)-2)/2)
		for i := 0; i < len(u16s); i++ {
			u16s[i] = uint16(data[2+i*2+1]) | uint16(data[2+i*2])<<8
		}
		data = []byte(string(utf16.Decode(u16s)))
	}
	// 移除 UTF-8 BOM
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}

	var segs []Segment
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	var id int
	var state int // 0:expect id, 1:expect time, 2:expect text
	var current Segment

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			if state == 2 && current.SourceText != "" {
				segs = append(segs, current)
			}
			state = 0
			continue
		}

		switch state {
		case 0:
			if _, err := strconv.Atoi(line); err == nil {
				id++
				current = Segment{ID: id}
				state = 1
			}
		case 1:
			parts := strings.Split(line, " --> ")
			if len(parts) != 2 {
				continue
			}
			start, err1 := parseSRTTime(parts[0])
			end, err2 := parseSRTTime(parts[1])
			if err1 != nil || err2 != nil {
				continue
			}
			current.Start = start
			current.End = end
			state = 2
		case 2:
			if current.SourceText != "" {
				current.SourceText += "\n"
			}
			current.SourceText += line
		}
	}

	if state == 2 && current.SourceText != "" {
		segs = append(segs, current)
	}

	return segs, scanner.Err()
}

func parseSRTTime(s string) (float64, error) {
	// 00:00:00,000 或 00:00:00.000
	s = strings.Replace(s, ",", ".", 1)
	t, err := time.Parse("15:04:05.000", strings.TrimSpace(s))
	if err != nil {
		return 0, err
	}
	// 转换为秒
	hour := t.Hour()
	min := t.Minute()
	sec := t.Second()
	ms := t.Nanosecond() / 1e6
	return float64(hour*3600+min*60+sec) + float64(ms)/1000.0, nil
}

// SaveProject 将项目保存为 JSON
func SaveProject(path string, p *Project) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// LoadProject 从 JSON 加载项目
func LoadProject(path string) (*Project, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p Project
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	return &p, nil
}
