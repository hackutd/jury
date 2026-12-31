package router

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

// readCSVUpload reads the entire "csv" multipart upload from the request.
// io.ReadAll is used instead of a single Read because a single Read can return
// fewer bytes than the file, and an empty file is valid (it imports nothing).
func readCSVUpload(ctx *gin.Context) (string, bool) {
	file, err := ctx.FormFile("csv")
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading CSV file from request: " + err.Error()})
		return "", false
	}

	f, err := file.Open()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error opening CSV file: " + err.Error()})
		return "", false
	}
	defer f.Close()

	content, err := io.ReadAll(f)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error reading CSV file: " + err.Error()})
		return "", false
	}

	return string(content), true
}
