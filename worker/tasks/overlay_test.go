package tasks

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFFmpegExecutor_GetOutputExtension(t *testing.T) {
	executor := NewTaskRunner()

	tests := []struct {
		taskType TaskType
		wantExt  string
	}{
		{TaskTypeOverlay, ".mp4"},
		{TaskTypeTranscode, ".mp4"},
		{TaskTypeExtract, ".mp3"},
	}

	for _, tt := range tests {
		t.Run(string(tt.taskType), func(t *testing.T) {
			got := executor.executor.GetOutputExtension(tt.taskType)
			if got != tt.wantExt {
				t.Errorf("GetOutputExtension() = %v, want %v", got, tt.wantExt)
			}
		})
	}
}

func TestTaskRunner_RunTask_MockMode(t *testing.T) {
	os.Setenv("MOCK_FFMPEG", "true")
	defer os.Unsetenv("MOCK_FFMPEG")

	runner := NewTaskRunner()

	inputPath := "/tmp/test_input.mp4"
	os.Create(inputPath)
	defer os.Remove(inputPath)

	subtitlePath := "/tmp/test_subs.srt"
	os.Create(subtitlePath)
	defer os.Remove(subtitlePath)

	tests := []struct {
		name       string
		taskType   TaskType
		videoID    string
		subtitleID string
		wantErr    bool
	}{
		{
			name:       "overlay task",
			taskType:   TaskTypeOverlay,
			videoID:    "test-video",
			subtitleID: "test-subs",
			wantErr:    false,
		},
		{
			name:     "transcode task",
			taskType: TaskTypeTranscode,
			videoID:  "test-video",
			wantErr:  false,
		},
		{
			name:     "extract task",
			taskType: TaskTypeExtract,
			videoID:  "test-video",
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outputFile, err := runner.RunTask(tt.taskType, inputPath, subtitlePath, tt.videoID, tt.subtitleID)
			if (err != nil) != tt.wantErr {
				t.Errorf("RunTask() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			expectedPath := filepath.Join(runner.GetWorkDir(), outputFile)
			if _, err := os.Stat(expectedPath); os.IsNotExist(err) && !tt.wantErr {
				t.Errorf("RunTask() output file not created")
			}
		})
	}
}

func TestTaskRunner_Cleanup(t *testing.T) {
	runner := NewTaskRunner()

	testFile := "test_cleanup.txt"
	testPath := filepath.Join(runner.GetWorkDir(), testFile)
	os.Create(testPath)

	err := runner.Cleanup(testFile)
	if err != nil {
		t.Errorf("Cleanup() error = %v", err)
	}

	if _, err := os.Stat(testPath); !os.IsNotExist(err) {
		t.Errorf("Cleanup() did not remove file")
	}
}
