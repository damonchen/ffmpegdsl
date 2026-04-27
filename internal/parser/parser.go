package parser

import (
	"bytes"
	"os"
	"strings"
	"text/template"

	"gopkg.in/yaml.v3"
)

// Parse 读取并解析VDL脚本文件
// 支持 text/template 预处理，可通过环境变量注入动态值
func Parse(path string) (*Project, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// 尝试模板预处理
	processed := applyTemplate(string(data))

	var p Project
	if err := yaml.Unmarshal([]byte(processed), &p); err != nil {
		return nil, err
	}
	return &p, p.Validate()
}

// applyTemplate 对文本进行模板渲染，失败时返回原文本
func applyTemplate(text string) string {
	tmpl, err := template.New("vdl").Parse(text)
	if err != nil {
		return text
	}

	envMap := make(map[string]string)
	for _, e := range os.Environ() {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) == 2 {
			envMap[parts[0]] = parts[1]
		}
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, envMap); err != nil {
		return text
	}
	return buf.String()
}
