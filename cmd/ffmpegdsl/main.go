package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ffmpegdsl/internal/compiler"
	"ffmpegdsl/internal/parser"
	"ffmpegdsl/pkg/translate"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: ffmpegdsl <script.vdl> [options] [extra ffmpeg args...]")
		fmt.Println("")
		fmt.Println("Options:")
		fmt.Println("  -n                Never overwrite existing output file")
		fmt.Println("  --snapshot TIME   Capture a single frame at TIME (seconds) as JPG")
		fmt.Println("")
		fmt.Println("Example:")
		fmt.Println("  ffmpegdsl demo.vdl                  # default: overwrite output")
		fmt.Println("  ffmpegdsl demo.vdl -n               # do not overwrite")
		fmt.Println("  ffmpegdsl demo.vdl --snapshot 5.0   # preview frame at 5s")
		os.Exit(1)
	}

	scriptPath := os.Args[1]
	overwrite := true // 默认覆盖
	snapshot := ""   // 截图时间点
	var extraArgs []string
	for i := 2; i < len(os.Args); i++ {
		arg := os.Args[i]
		if arg == "-n" {
			overwrite = false
		} else if arg == "-y" {
			overwrite = true
		} else if arg == "--snapshot" && i+1 < len(os.Args) {
			snapshot = os.Args[i+1]
			i++
		} else {
			extraArgs = append(extraArgs, arg)
		}
	}

	// 检查 ffmpeg 是否存在
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		fmt.Fprintf(os.Stderr, "Error: ffmpeg not found in PATH. Please install ffmpeg first.\n")
		os.Exit(1)
	}

	// 解析DSL
	project, err := parser.Parse(scriptPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Parse error: %v\n", err)
		os.Exit(1)
	}

	var cleanup func()
	// 音视频翻译流水线（如果启用）
	if project.Translate != nil && project.Translate.Enabled {
		videoPath := findFirstVideoAsset(project)
		if videoPath == "" {
			fmt.Fprintln(os.Stderr, "Error: translate enabled but no video asset found in sequence")
			os.Exit(1)
		}

		cfg := translate.PipelineConfig{
			SourceLang:   project.Translate.SourceLang,
			TargetLang:   project.Translate.TargetLang,
			Voice:        project.Translate.Voice,
			Model:        project.Translate.Model,
			Engine:       project.Translate.Engine,
			SegmentsPath: project.Translate.SegmentsPath,
			OutputAudio:  project.Translate.OutputAudio,
		}

		finalAudio, c, err := translate.RunPipeline(videoPath, cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Translation pipeline failed: %v\n", err)
			os.Exit(1)
		}
		cleanup = c

		// 将翻译音频注入为音轨，替换默认跟随
		project.Assets["__translated_audio__"] = parser.Asset{
			Type: "audio",
			Src:  finalAudio,
		}
		project.Audio = []parser.AudioTrack{{
			Asset:  "__translated_audio__",
			Volume: 1.0,
		}}
	}

	// 截图模式：修改输出为 jpg
	if snapshot != "" {
		ext := filepath.Ext(project.Output.File)
		if ext != "" {
			project.Output.File = project.Output.File[:len(project.Output.File)-len(ext)] + ".jpg"
		} else {
			project.Output.File = project.Output.File + ".jpg"
		}
	}

	// 编译为 ffmpeg 参数
	args, err := compiler.Compile(project, snapshot != "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Compile error: %v\n", err)
		os.Exit(1)
	}

	if overwrite {
		args = append([]string{"-y"}, args...)
	} else {
		args = append([]string{"-n"}, args...)
	}

	// 截图模式：移除音频相关参数（图片不支持音频）
	if snapshot != "" {
		var cleaned []string
		mapCount := 0
		skipNext := false
		for _, arg := range args {
			if skipNext {
				skipNext = false
				continue
			}
			if arg == "-map" {
				mapCount++
				if mapCount > 1 {
					skipNext = true
					continue
				}
			}
			if arg == "-c:a" {
				skipNext = true
				continue
			}
			if arg == "-an" {
				continue
			}
			cleaned = append(cleaned, arg)
		}
		args = cleaned
		// 将 -ss / -vframes 插在输出文件之前
		outputFile := args[len(args)-1]
		args = args[:len(args)-1]
		args = append(args, "-ss", snapshot, "-vframes", "1", outputFile)
	}

	args = append(args, extraArgs...)

	fmt.Println("[ffmpegdsl] Running command:")
	fmt.Printf("ffmpeg %s\n", strings.Join(args, " "))
	fmt.Println()

	cmd := exec.Command("ffmpeg", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "\nExecution error: %v\n", err)
		os.Exit(1)
	}

	if cleanup != nil {
		cleanup()
	}

	fmt.Println("\n[ffmpegdsl] Done.")
}

// findFirstVideoAsset 从 sequence 中找到第一个视频素材的文件路径
func findFirstVideoAsset(p *parser.Project) string {
	for _, clip := range p.Sequence {
		if asset, ok := p.Assets[clip.Asset]; ok && asset.Type == "video" {
			return asset.Src
		}
	}
	return ""
}
