package main

import (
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

func (cfg apiConfig) createAssetFilePath(videoID, contentType string) string {
	return fmt.Sprintf("%s/%s%s", cfg.assetsRoot, videoID, mapContentTypeToExtension(contentType))
}

func (cfg apiConfig) createHTTPEndpoint(assetFilepath string) string {
	return fmt.Sprintf("http://localhost:%s/%s", cfg.port, assetFilepath)
}
