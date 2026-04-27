package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"ffmpegdsl/pkg/translate"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	switch cmd {
	case "extract":
		cmdExtract(os.Args[2:])
	case "transcribe":
		cmdTranscribe(os.Args[2:])
	case "translate":
		cmdTranslate(os.Args[2:])
	case "synthesize":
		cmdSynthesize(os.Args[2:])
	case "assemble":
		cmdAssemble(os.Args[2:])
	case "pipeline":
		cmdPipeline(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Usage: audio-translate <command> [options]")
	fmt.Println("")
	fmt.Println("Commands:")
	fmt.Println("  extract      从视频提取音频")
	fmt.Println("  transcribe   语音识别（whisper 或 srt 导入）")
	fmt.Println("  translate    翻译文本")
	fmt.Println("  synthesize   文本转语音")
	fmt.Println("  assemble     按时间轴合并音频片段")
	fmt.Println("  pipeline     一键执行完整流程")
	fmt.Println("")
	fmt.Println("Examples:")
	fmt.Println("  audio-translate extract -i video.mp4 -o audio.wav")
	fmt.Println("  audio-translate transcribe -i audio.wav -o segments.json --lang zh")
	fmt.Println("  audio-translate translate -i segments.json -o segments_en.json --tl en")
	fmt.Println("  audio-translate synthesize -i segments_en.json -o tts/ --tl en")
	fmt.Println("  audio-translate assemble -i segments_en.json -o final.wav")
	fmt.Println("  audio-translate pipeline -i video.mp4 -o final.mp4 --sl zh --tl en")
}

func cmdExtract(args []string) {
	fs := flag.NewFlagSet("extract", flag.ExitOnError)
	input := fs.String("i", "", "输入视频文件")
	output := fs.String("o", "audio.wav", "输出音频文件")
	fs.Parse(args)

	if *input == "" {
		fmt.Fprintln(os.Stderr, "Error: -i 参数必填")
		fs.Usage()
		os.Exit(1)
	}

	fmt.Printf("[extract] 从 %s 提取音频...\n", *input)
	if err := translate.ExtractAudio(*input, *output); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[extract] 完成: %s\n", *output)
}

func cmdTranscribe(args []string) {
	fs := flag.NewFlagSet("transcribe", flag.ExitOnError)
	input := fs.String("i", "", "输入音频文件（或 srt 文件）")
	output := fs.String("o", "segments.json", "输出 JSON 文件")
	lang := fs.String("lang", "auto", "源语言（如 zh, en, ja）")
	engine := fs.String("engine", "whisper", "引擎：whisper 或 srt")
	model := fs.String("model", "small", "whisper 模型（tiny/base/small/medium/large）")
	fs.Parse(args)

	if *input == "" {
		fmt.Fprintln(os.Stderr, "Error: -i 参数必填")
		fs.Usage()
		os.Exit(1)
	}

	var segs []translate.Segment
	var err error

	if strings.ToLower(*engine) == "srt" || strings.HasSuffix(strings.ToLower(*input), ".srt") {
		fmt.Printf("[transcribe] 从 SRT 导入 %s...\n", *input)
		segs, err = translate.ImportFromSRT(*input)
	} else {
		fmt.Printf("[transcribe] 使用 whisper (%s) 识别 %s...\n", *model, *input)
		transcriber := &translate.WhisperTranscriber{Model: *model}
		segs, err = transcriber.Transcribe(*input, *lang)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	proj := &translate.Project{
		Version:        "1.0",
		SourceLanguage: *lang,
		Segments:       segs,
	}
	if err := translate.SaveProject(*output, proj); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[transcribe] 完成: %d 个片段 -> %s\n", len(segs), *output)
}

func cmdTranslate(args []string) {
	fs := flag.NewFlagSet("translate", flag.ExitOnError)
	input := fs.String("i", "", "输入 JSON 文件")
	output := fs.String("o", "", "输出 JSON 文件")
	targetLang := fs.String("tl", "en", "目标语言")
	fs.Parse(args)

	if *input == "" || *output == "" {
		fmt.Fprintln(os.Stderr, "Error: -i 和 -o 参数必填")
		fs.Usage()
		os.Exit(1)
	}

	proj, err := translate.LoadProject(*input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	proj.TargetLanguage = *targetLang
	translator := &translate.CmdTranslator{}

	fmt.Printf("[translate] 翻译 %d 个片段 (%s -> %s)...\n", len(proj.Segments), proj.SourceLanguage, *targetLang)
	if err := translate.BatchTranslate(proj, translator); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if err := translate.SaveProject(*output, proj); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[translate] 完成: %s\n", *output)
}

func cmdSynthesize(args []string) {
	fs := flag.NewFlagSet("synthesize", flag.ExitOnError)
	input := fs.String("i", "", "输入 JSON 文件")
	outputDir := fs.String("o", "tts", "TTS 音频输出目录")
	lang := fs.String("lang", "en", "目标语言")
	voice := fs.String("voice", "", "TTS 音色（如 zh-CN-XiaoxiaoNeural）")
	fs.Parse(args)

	if *input == "" {
		fmt.Fprintln(os.Stderr, "Error: -i 参数必填")
		fs.Usage()
		os.Exit(1)
	}

	proj, err := translate.LoadProject(*input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	var tts translate.TTS = &translate.EdgeTTSSynthesizer{}
	if os.Getenv("TTS_CMD") != "" {
		tts = &translate.CmdTTS{}
	}

	fmt.Printf("[synthesize] 生成 TTS 音频到 %s...\n", *outputDir)
	if err := translate.BatchSynthesize(proj, tts, *outputDir, *lang, *voice); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if err := translate.SaveProject(*input, proj); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[synthesize] 完成: %d 个音频片段 -> %s\n", len(proj.Segments), *outputDir)
}

func cmdAssemble(args []string) {
	fs := flag.NewFlagSet("assemble", flag.ExitOnError)
	input := fs.String("i", "", "输入 JSON 文件")
	output := fs.String("o", "final_audio.wav", "输出音频文件")
	fs.Parse(args)

	if *input == "" {
		fmt.Fprintln(os.Stderr, "Error: -i 参数必填")
		fs.Usage()
		os.Exit(1)
	}

	proj, err := translate.LoadProject(*input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("[assemble] 按时间轴合并 %d 个音频片段...\n", len(proj.Segments))
	if err := translate.AssembleAudio(proj, *output, translate.AssembleOptions{}); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[assemble] 完成: %s\n", *output)
}

func cmdPipeline(args []string) {
	fs := flag.NewFlagSet("pipeline", flag.ExitOnError)
	input := fs.String("i", "", "输入视频文件")
	output := fs.String("o", "output.wav", "输出音频文件")
	sourceLang := fs.String("sl", "zh", "源语言")
	targetLang := fs.String("tl", "en", "目标语言")
	voice := fs.String("voice", "", "TTS 音色")
	fs.Parse(args)

	if *input == "" {
		fmt.Fprintln(os.Stderr, "Error: -i 参数必填")
		fs.Usage()
		os.Exit(1)
	}

	cfg := translate.PipelineConfig{
		SourceLang:  *sourceLang,
		TargetLang:  *targetLang,
		Voice:       *voice,
		OutputAudio: *output,
	}

	finalAudio, cleanup, err := translate.RunPipeline(*input, cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer cleanup()

	fmt.Printf("[pipeline] 翻译后音频: %s\n", finalAudio)
	fmt.Println("[pipeline] 完成！你可以用 ffmpegdsl 将音频嵌入视频：")
	fmt.Printf("  ffmpegdsl your_script.vdl  # 在 audio 中引用 %s\n", finalAudio)
}
