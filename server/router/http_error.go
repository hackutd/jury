package router

import (
	"errors"

	"github.com/gin-gonic/gin"
)

type statusError struct {
	status  int
	message string
}

func (e *statusError) Error() string {
	return e.message
}

func httpError(status int, message string) error {
	return &statusError{status: status, message: message}
}

func respondWithError(ctx *gin.Context, fallbackStatus int, fallbackPrefix string, err error) {
	var se *statusError
	if errors.As(err, &se) {
		ctx.JSON(se.status, gin.H{"error": se.message})
		return
	}

	msg := err.Error()
	if fallbackPrefix != "" {
		msg = fallbackPrefix + ": " + msg
	}
	ctx.JSON(fallbackStatus, gin.H{"error": msg})
}
