package translate

import (
	"fmt"
	"os/exec"
)

// ExtractAudio 从视频中提取音频为 WAV
func ExtractAudio(videoPath, outputPath string) error {
	cmd := exec.Command("ffmpeg", "-y", "-i", videoPath,
		"-vn",
		"-acodec", "pcm_s16le",
		"-ar", "44100",
		"-ac", "2",
		outputPath,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg extract failed: %w\n%s", err, string(out))
	}
	return nil
}
