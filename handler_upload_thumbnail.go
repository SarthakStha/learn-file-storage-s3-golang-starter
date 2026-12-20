package main

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"

	"github.com/bootdotdev/learn-file-storage-s3-golang-starter/internal/auth"
	"github.com/google/uuid"
)

func (cfg *apiConfig) handlerUploadThumbnail(w http.ResponseWriter, r *http.Request) {
	videoIDString := r.PathValue("videoID")
	videoID, err := uuid.Parse(videoIDString)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid ID", err)
		return
	}

	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Couldn't find JWT", err)
		return
	}

	userID, err := auth.ValidateJWT(token, cfg.jwtSecret)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Couldn't validate JWT", err)
		return
	}

	fmt.Println("uploading thumbnail for video", videoID, "by user", userID)

	const maxMemory = 10 << 20
	r.ParseMultipartForm(maxMemory)

	file, header, err := r.FormFile("thumbnail")
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Unable to parse the file", err)
		return
	}
	defer file.Close()

	// mime.ParsedMediaType is more robust because Content-Type Header might contain
	// additional parameter like: Content-Type: image/jpeg; charset=utf-8
	mediaType, _, err := mime.ParseMediaType(header.Header.Get("Content-Type"))
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Unable to parse media type", err)
		return
	}

	if !(mediaType == "image/png" || mediaType == "image/jpeg") {
		respondWithError(w, http.StatusBadRequest, "Invalid Content-Type Header", nil)
		return
	}

	// This loads all the data into memory which is expensive and might not be always be feasible
	//fileData, err := io.ReadAll(file)
	//if err != nil {
	//	respondWithError(w, http.StatusBadRequest, "Unable to read the file", err)
	//	return
	//}

	video, err := cfg.db.GetVideo(videoID)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Database Error", err)
		return
	}

	if video.UserID != userID {
		respondWithError(w, http.StatusUnauthorized, "Unauthorized", err)
		return
	}

	// the perm parameter in teh os.WriteFile() sets the file access permission of the created file
	// there are three permission in the order: {Read, Write, Execute}, For owner, group & user
	// why use 0644 for the permission
	// 0 : tells golang the give integer is a octal number
	// 6 : owner permission, (6) base 8 = (110) base 2, so the owner has read and write access
	// 4 : group permission, (4) base 8 = (100) base 2, so the group has read access only
	// 4 : user  permission, (4) base 8 = (100) base 2, so the user  has read access only
	// Sample results of ls -l: -rw-r--r--@
	//thumbnailAssetPath := cfg.createAssetFilePath(videoIDString, contentType)
	//if err = os.WriteFile(thumbnailAssetPath, fileData, 0644); err != nil {
	//	respondWithError(w, http.StatusInternalServerError, "Unable to store the file", err)
	//	return
	//}

	// os.Create: creates or overwrites the file with R & W permission for everyone

	thumbnailAssetPath, err := cfg.createAssetFilePath(mediaType)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Unable to create asset path", err)
	}

	assetFile, err := os.Create(thumbnailAssetPath)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Unable to create the file", err)
		return
	}
	defer assetFile.Close()

	// copy() avoids memory limitation by buffering the file and direcly writing to disk.
	if _, err := io.Copy(assetFile, file); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Unable to write to file", err)
		return
	}

	thumbnailEndPoint := cfg.createHTTPEndpoint(thumbnailAssetPath)
	video.ThumbnailURL = &thumbnailEndPoint
	if err := cfg.db.UpdateVideo(video); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Database Error", err)
		return
	}

	respondWithJSON(w, http.StatusOK, video)
}
