package translate

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Translator 翻译接口
type Translator interface {
	Translate(texts []string, sourceLang, targetLang string) ([]string, error)
}

// EchoTranslator 默认透传翻译器（直接复制原文）
type EchoTranslator struct{}

func (e *EchoTranslator) Translate(texts []string, sourceLang, targetLang string) ([]string, error) {
	result := make([]string, len(texts))
	copy(result, texts)
	return result, nil
}

// CmdTranslator 调用外部命令进行翻译
// 环境变量：TRANSLATE_CMD 指定命令模板，如 "my-translate --sl {{.SL}} --tl {{.TL}}"
// 标准输入传入 JSON 数组 ["text1", "text2"]，标准输出返回 JSON 数组
// 如果没有设置 TRANSLATE_CMD，则回退到 EchoTranslator
type CmdTranslator struct{}

func (c *CmdTranslator) Translate(texts []string, sourceLang, targetLang string) ([]string, error) {
	cmdStr := os.Getenv("TRANSLATE_CMD")
	if cmdStr == "" {
		return (&EchoTranslator{}).Translate(texts, sourceLang, targetLang)
	}

	cmdStr = strings.ReplaceAll(cmdStr, "{{.SL}}", sourceLang)
	cmdStr = strings.ReplaceAll(cmdStr, "{{.TL}}", targetLang)

	parts := strings.Fields(cmdStr)
	cmd := exec.Command(parts[0], parts[1:]...)

	// 输入 JSON 数组
	input, _ := json.Marshal(texts)
	cmd.Stdin = strings.NewReader(string(input))

	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("translate cmd failed: %w\n%s", err, string(out))
	}

	var result []string
	if err := json.Unmarshal(out, &result); err != nil {
		return nil, fmt.Errorf("translate cmd output parse failed: %w", err)
	}
	return result, nil
}

// BatchTranslate 批量翻译项目中的所有片段
func BatchTranslate(p *Project, translator Translator) error {
	var texts []string
	for i := range p.Segments {
		texts = append(texts, p.Segments[i].SourceText)
	}

	translated, err := translator.Translate(texts, p.SourceLanguage, p.TargetLanguage)
	if err != nil {
		return err
	}

	for i := range p.Segments {
		p.Segments[i].TranslatedText = translated[i]
	}
	return nil
}

