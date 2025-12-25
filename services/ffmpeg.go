package services

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"
)

// CompressionResult holds the output of a compression job
type CompressionResult struct {
	OriginalSize   int64
	CompressedSize int64
	OutputPath     string
	Skipped        bool
}

// GetVideoBitrate returns the bitrate of the video in bits per second
func GetVideoBitrate(inputPath string) (int, error) {
	cmd := exec.Command("ffprobe", 
		"-v", "error", 
		"-select_streams", "v:0", 
		"-show_entries", "stream=bit_rate", 
		"-of", "default=noprint_wrappers=1:nokey=1", 
		inputPath,
	)
	
	output, err := cmd.CombinedOutput()
	if err != nil {
		return 0, err
	}

	bitrateStr := strings.TrimSpace(string(output))
	if bitrateStr == "N/A" || bitrateStr == "" {
		return 0, nil 
	}

	return strconv.Atoi(bitrateStr)
}

// CompressMedia handles processing of video and images
func CompressMedia(ctx context.Context, inputPath string, outputDir string, logger *zap.Logger) (*CompressionResult, error) {
	file, err := os.Open(inputPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %v", err)
	}
	defer file.Close()

	buffer := make([]byte, 512)
	_, err = file.Read(buffer)
	if err != nil && err.Error() != "EOF" {
		return nil, fmt.Errorf("failed to read file header: %v", err)
	}
	
	mimeType := http.DetectContentType(buffer)
	file.Close()

	baseName := filepath.Base(inputPath)
	ext := filepath.Ext(baseName)
	nameWithoutExt := strings.TrimSuffix(baseName, ext)
	
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create output dir: %v", err)
	}

	originalSize, _ := getFileSize(inputPath)
	var outputFilename string
	var cmd *exec.Cmd

	if strings.Contains(mimeType, "video") {
		// Smart Compression: Skip if low bitrate
		targetBitrate := 1500000 // 1500k
		inputBitrate, err := GetVideoBitrate(inputPath)
		
		if err == nil && inputBitrate > 0 && inputBitrate < targetBitrate {
			logger.Info("Skipping compression due to low bitrate", 
				zap.Int("input_bitrate", inputBitrate), 
				zap.Int("target_bitrate", targetBitrate))
			
			outputFilename = baseName 
			// Avoid overwrite conflict if simple copy
			outputFilename = nameWithoutExt + "_optimized" + ext 
			finalOutputPath := filepath.Join(outputDir, outputFilename)

			if err := copyFile(inputPath, finalOutputPath); err != nil {
				return nil, fmt.Errorf("failed to copy file: %v", err)
			}

			return &CompressionResult{
				OriginalSize:   originalSize,
				CompressedSize: originalSize,
				OutputPath:     outputFilename,
				Skipped:        true,
			}, nil
		}
		
		outputFilename = nameWithoutExt + "_compressed.mp4"
		finalOutputPath := filepath.Join(outputDir, outputFilename)

		ctxTimeout, cancel := context.WithTimeout(ctx, 15*time.Minute)
		defer cancel()

		cmd = exec.CommandContext(ctxTimeout, "ffmpeg", "-y", "-i", inputPath, 
			"-c:v", "libx265", "-crf", "28", "-preset", "medium", 
			"-c:a", "aac", "-b:a", "128k", 
			finalOutputPath)

		if err := runCommand(ctxTimeout, cmd); err != nil {
			return nil, fmt.Errorf("video compression failed: %v", err)
		}

		compressedSize, _ := getFileSize(finalOutputPath)
		return &CompressionResult{
			OriginalSize:   originalSize,
			CompressedSize: compressedSize,
			OutputPath:     outputFilename,
			Skipped:        false,
		}, nil

	} else if strings.Contains(mimeType, "image") {
		outputFilename = nameWithoutExt + ".webp"
		finalOutputPath := filepath.Join(outputDir, outputFilename)
		
		ctxTimeout, cancel := context.WithTimeout(ctx, 15*time.Minute)
		defer cancel()

		cmd = exec.CommandContext(ctxTimeout, "ffmpeg", "-y", "-i", inputPath, "-c:v", "libwebp", "-q:v", "75", finalOutputPath)
		
		if err := runCommand(ctxTimeout, cmd); err != nil {
			return nil, fmt.Errorf("image compression failed: %v", err)
		}
		
		compressedSize, _ := getFileSize(finalOutputPath)
		return &CompressionResult{
			OriginalSize:   originalSize,
			CompressedSize: compressedSize,
			OutputPath:     outputFilename, 
			Skipped:        false,
		}, nil
	}

	return nil, fmt.Errorf("unsupported mime type: %s", mimeType)
}

func runCommand(ctx context.Context, cmd *exec.Cmd) error {
	output, err := cmd.CombinedOutput()
	if err != nil {
		if cmd.ProcessState != nil && cmd.ProcessState.Exited() {
			return fmt.Errorf("ffmpeg error: %s, output: %s", err, string(output))
		}
		// Explicit context check compatible with older Go versions or cross-platform
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("process timed out after 15 minutes")
		}
		return fmt.Errorf("ffmpeg execution error: %s, output: %s", err, string(output))
	}
	return nil
}

func getFileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func copyFile(src, dst string) error {
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	destFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, sourceFile)
	return err
}
