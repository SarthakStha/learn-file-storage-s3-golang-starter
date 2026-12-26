package main

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/bootdotdev/learn-file-storage-s3-golang-starter/internal/auth"
	"github.com/google/uuid"
)

func (cfg *apiConfig) handlerUploadVideo(w http.ResponseWriter, r *http.Request) {
	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Unauthorized", err)
		return
	}

	userID, err := auth.ValidateJWT(token, cfg.jwtSecret)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Unauthorized", err)
		return
	}

	videoIDString := r.PathValue("videoID")
	videoID, err := uuid.Parse(videoIDString)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid UUID", err)
		return
	}

	dbVideo, err := cfg.db.GetVideo(videoID)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Unable to get the video", err)
		return
	}

	if userID != dbVideo.UserID {
		respondWithError(w, http.StatusUnauthorized, "Unauthorized", err)
		return
	}

	const uploadLimit = 1 << 30
	r.Body = http.MaxBytesReader(w, r.Body, uploadLimit)
	// MaxBytesReader limits the maximum file size that can be uploaded
	// While ParseMultipartForm limits the number of bytes read in memory
	// The spilled over bytes get stored in tmp files
	// By default FormFile uses 32 mb
	// ParseMultipartForm allows us to explicitly set the buffer size
	//const maxMemory = 10 << 20
	//r.ParseMultipartForm(maxMemory)

	videoFile, header, err := r.FormFile("video")
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Unable to create the file", err)
		return
	}
	defer videoFile.Close()

	mediaType, _, err := mime.ParseMediaType(header.Header.Get("Content-Type"))
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Missing Content-Type Header", err)
		return
	}

	if mediaType != "video/mp4" {
		respondWithError(w, http.StatusBadRequest, "Invalid file format", err)
		return
	}

	tmpFileName, err := createAssetFileName(mediaType)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Unable to generate file name", err)
		return
	}
	defer os.Remove(tmpFileName)

	tmpFile, err := os.CreateTemp("", tmpFileName)
	tmpFilePath := tmpFile.Name()
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Unable to create the file", err)
		return
	}
	defer tmpFile.Close()

	if _, err := io.Copy(tmpFile, videoFile); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Unable to write to file", err)
		return
	}

	if _, err := tmpFile.Seek(0, io.SeekStart); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Unable to seek the file", err)
		return
	}

	aspectRatio, err := getVideoAspectRatio(tmpFilePath)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Unable to get video metadata", err)
		return
	}

	folder := ""
	switch aspectRatio {
	case "16:9":
		folder = "landscape"
	case "9:16":
		folder = "portrait"
	default:
		folder = "other"
	}

	processedFIlePath, err := processVideoForFastStart(tmpFilePath)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Unable to process the video", err)
		return
	}

	processedFile, err := os.Open(processedFIlePath)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Unable to open processed file", err)
		return
	}
	defer os.Remove(processedFIlePath)
	defer processedFile.Close()

	objectPath := filepath.Join(folder, tmpFileName)
	inputObj := s3.PutObjectInput{
		Bucket:      &cfg.s3Bucket,
		Key:         &objectPath,
		Body:        processedFile,
		ContentType: &mediaType,
	}

	if _, err := cfg.s3Client.PutObject(r.Context(), &inputObj); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Unable to create the object", err)
		return
	}

	//s3URL := cfg.createS3URL(objectPath)
	//s3URL := fmt.Sprintf("%s,%s", cfg.s3Bucket, objectPath)
	s3URL := fmt.Sprintf("http://%s/%s", cfg.s3CfDistribution, objectPath)
	dbVideo.VideoURL = &s3URL
	if cfg.db.UpdateVideo(dbVideo) != nil {
		respondWithError(w, http.StatusInternalServerError, "Unable to update the video URL", err)
		return
	}

	//finalVideo, err := cfg.dbVideoToSignedVideo(dbVideo)
	//if err != nil {
	//	respondWithError(w, http.StatusInternalServerError, "Unable to get signed URL", err)
	//	return
	//}

	respondWithJSON(w, http.StatusOK, dbVideo)
}
