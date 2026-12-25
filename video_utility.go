package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/bootdotdev/learn-file-storage-s3-golang-starter/internal/database"
)

func getVideoAspectRatio(filePath string) (string, error) {
	cmd := exec.Command(
		"ffprobe",
		"-v", "error",
		"-print_format", "json",
		"-show_streams",
		filePath,
	)

	output, err := cmd.Output()
	if err != nil {
		// always thought errors.As & errors.AsType were only used to check if a specific
		// error was present in the err's tree. But they also assign the matching type
		// to the target type pointer passed. So you can use the specific error and it's
		// specific methods. Like the exec.ExitError.Stderr used here.
		// var cmdError *exec.ExitError
		// if errors.As(err, &cmdError) {
		if cmdError, match := errors.AsType[*exec.ExitError](err); match {
			return "", fmt.Errorf(
				"Error while executing ffprobe: %s, %s",
				err.Error(),
				string(cmdError.Stderr),
			)
		}
		return "", err
	}

	videoJSON := struct {
		Streams []struct {
			Index              int    `json:"index"`
			Width              int    `json:"width"`
			Height             int    `json:"height"`
			CodedWidth         int    `json:"coded_width"`
			CodedHeight        int    `json:"coded_height"`
			DisplayAspectRatio string `json:"display_aspect_ratio"`
		} `json:"streams"`
	}{}
	if err := json.Unmarshal(output, &videoJSON); err != nil {
		return "", err
	}

	if len(videoJSON.Streams) == 0 {
		return "", errors.New("Unable to find any video steams")
	}

	displayAspectRatio := videoJSON.Streams[0].DisplayAspectRatio
	if displayAspectRatio != "16:9" && displayAspectRatio != "9:16" {
		return "other", nil
	}

	return displayAspectRatio, nil
}

func processVideoForFastStart(filePath string) (string, error) {
	prefix := ".processed"
	outputFilePath := filePath + prefix

	cmd := exec.Command(
		"ffmpeg",
		"-i", filePath,
		"-c", "copy",
		"-movflags", "faststart",
		"-f", "mp4",
		outputFilePath,
	)

	// For this use case using cmd.Output() looks like the cleaner option, but it's also
	// worth exploring cmd.Run() redirecting the stdin , stderr, stdout to a bytes.Buffer
	// or any other io.Reader for stdin and io.Writer for stderr & stdout.
	_, err := cmd.Output()
	if err != nil {
		if cmdError, match := errors.AsType[*exec.ExitError](err); match {
			return "", fmt.Errorf(
				"Error while executing ffprobe: %s, %s",
				err.Error(),
				string(cmdError.Stderr),
			)
		}
		return "", err
	}

	return outputFilePath, nil
}

func generatePresignedURL(s3Client *s3.Client, bucket, key string, expireTime time.Duration) (string, error) {
	preSignedClient := s3.NewPresignClient(s3Client)
	getObj := s3.GetObjectInput{
		// Here aws.String also returns the pointer to the parameter passed.
		// So why use aws.String() over just &parameter?
		//Bucket: &bucket,
		//Key:    &key,
		// In this case, it doesn't matter but in case of string literal go won't allow
		// you to directly pass a string literal by reference eg: &"Hello, World!" // Not allowed
		// so using aws.String() allows you to avoid a tempory variable allocation.
		// aws.String(), aws.Int32(), aws.Bool() is used extensively in the AWS SDK. Worth knowing.
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}

	// No HTTP request is made here so, context.Backgroud() is fine.
	presignedURL, err := preSignedClient.PresignGetObject(
		context.TODO(),
		&getObj,
		s3.WithPresignExpires(expireTime),
	)
	if err != nil {
		return "", err
	}
	return presignedURL.URL, nil
}

func (cfg *apiConfig) dbVideoToSignedVideo(video database.Video) (database.Video, error) {
	if video.VideoURL == nil {
		return video, nil
	}

	tokens := strings.Split(*video.VideoURL, ",")
	if len(tokens) != 2 {
		return video, fmt.Errorf("Misformatted thumbnailURL, expecting: <bucket>,<key>")
	}

	bucket := tokens[0]
	key := tokens[1]
	presignedURL, err := generatePresignedURL(cfg.s3Client, bucket, key, 5*time.Minute)
	if err != nil {
		return video, err
	}

	video.VideoURL = &presignedURL
	return video, nil
}
