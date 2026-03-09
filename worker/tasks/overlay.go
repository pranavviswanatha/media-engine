package tasks

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type TaskType string

const (
	TaskTypeOverlay   TaskType = "overlay"
	TaskTypeTranscode TaskType = "transcode"
	TaskTypeExtract   TaskType = "extract"
)

type TaskExecutor interface {
	Execute(inputPath, outputPath, subtitlePath string) error
	GetOutputExtension() string
}

type FFmpegExecutor struct {
	mockMode bool
	mockCmd  []string
}

func NewFFmpegExecutor() *FFmpegExecutor {
	return &FFmpegExecutor{
		mockMode: os.Getenv("MOCK_FFMPEG") == "true",
	}
}

func (e *FFmpegExecutor) SetMockCommand(cmd []string) {
	e.mockMode = true
	e.mockCmd = cmd
}

func (e *FFmpegExecutor) ExecuteOverlay(inputPath, outputPath, subtitlePath string) error {
	if e.mockMode {
		return e.mockExecute([]string{"-i", inputPath, "-vf", "subtitles=" + subtitlePath, outputPath})
	}

	cmd := exec.Command("ffmpeg", "-y", "-i", inputPath, "-vf", "subtitles="+subtitlePath, outputPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg overlay failed: %w", err)
	}
	return nil
}

func (e *FFmpegExecutor) ExecuteTranscode(inputPath, outputPath string) error {
	if e.mockMode {
		return e.mockExecute([]string{"-i", inputPath, "-vf", "scale=-2:480", "-c:a", "copy", outputPath})
	}

	cmd := exec.Command("ffmpeg", "-y", "-i", inputPath, "-vf", "scale=-2:480", "-c:a", "copy", outputPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg transcode failed: %w", err)
	}
	return nil
}

func (e *FFmpegExecutor) ExecuteExtract(inputPath, outputPath string) error {
	if e.mockMode {
		return e.mockExecute([]string{"-i", inputPath, "-vn", "-acodec", "libmp3lame", outputPath})
	}

	cmd := exec.Command("ffmpeg", "-y", "-i", inputPath, "-vn", "-acodec", "libmp3lame", outputPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg extract failed: %w", err)
	}
	return nil
}

func (e *FFmpegExecutor) GetOutputExtension(taskType TaskType) string {
	switch taskType {
	case TaskTypeExtract:
		return ".mp3"
	default:
		return ".mp4"
	}
}

func (e *FFmpegExecutor) mockExecute(args []string) error {
	fmt.Println("MOCK FFmpeg:", strings.Join(args, " "))
	for i := len(args) - 1; i >= 0; i-- {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") && (strings.HasSuffix(arg, ".mp4") || strings.HasSuffix(arg, ".mp3")) {
			os.Create(arg)
			return nil
		}
	}
	_, err := os.Create("/tmp/mock_output.mp4")
	return err
}

type TaskRunner struct {
	executor *FFmpegExecutor
	workDir  string
}

func NewTaskRunner() *TaskRunner {
	workDir := "/tmp/media-work"
	os.MkdirAll(workDir, 0755)
	return &TaskRunner{
		executor: NewFFmpegExecutor(),
		workDir:  workDir,
	}
}

func (r *TaskRunner) RunTask(taskType TaskType, inputPath, subtitlePath, inputVideoID, subtitleID string) (string, error) {
	ext := r.executor.GetOutputExtension(taskType)
	outputFilename := fmt.Sprintf("%s_%s%s", inputVideoID, string(taskType), ext)
	outputPath := filepath.Join(r.workDir, outputFilename)

	switch taskType {
	case TaskTypeOverlay:
		if err := r.executor.ExecuteOverlay(inputPath, outputPath, subtitlePath); err != nil {
			return "", err
		}
	case TaskTypeTranscode:
		if err := r.executor.ExecuteTranscode(inputPath, outputPath); err != nil {
			return "", err
		}
	case TaskTypeExtract:
		if err := r.executor.ExecuteExtract(inputPath, outputPath); err != nil {
			return "", err
		}
	default:
		return "", fmt.Errorf("unknown task type: %s", taskType)
	}

	return outputFilename, nil
}

func (r *TaskRunner) Cleanup(filename string) error {
	filepath := filepath.Join(r.workDir, filename)
	return os.Remove(filepath)
}

func (r *TaskRunner) GetWorkDir() string {
	return r.workDir
}
