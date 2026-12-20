package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
)

func (cfg apiConfig) ensureAssetsDir() error {
	if _, err := os.Stat(cfg.assetsRoot); os.IsNotExist(err) {
		return os.Mkdir(cfg.assetsRoot, 0755)
	}
	return nil
}

func mapContentTypeToExtension(contentType string) string {
	tokens := strings.Split(contentType, "/")
	if len(tokens) < 2 {
		return ".bin"
	}

	return "." + tokens[1]
}

func createAssetFileName(contentType string) (string, error) {
	assetID := make([]byte, 32)
	if _, err := rand.Read(assetID); err != nil {
		return "", err
	}

	encodedID := base64.RawURLEncoding.EncodeToString(assetID)
	ext := mapContentTypeToExtension(contentType)
	return encodedID + ext, nil
}

func (cfg apiConfig) createAssetFilePath(contentType string) (string, error) {
	filename, err := createAssetFileName(contentType)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%s/%s", cfg.assetsRoot, filename), nil
}

func (cfg apiConfig) createFileServerURL(assetFilepath string) string {
	return fmt.Sprintf("http://localhost:%s/%s", cfg.port, assetFilepath)
}

func (cfg apiConfig) createS3URL(key string) string {
	return fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", cfg.s3Bucket, cfg.s3Region, key)
}
