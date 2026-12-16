package router

import (
	"crypto/subtle"
	"fmt"
	"server/config"
	"server/database"

	"github.com/gin-gonic/gin"
)

// Authenticate Judge with Bearer token
func AuthenticateJudge() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		authHeader := ctx.GetHeader("Authorization")
		if authHeader == "" {
			no("Authorization header required with Bearer token", ctx)
			return
		}

		// Make sure the auth header starts with "Bearer "
		if len(authHeader) < 7 || authHeader[:7] != "Bearer " {
			no("Invalid Authorization header, illegal format detected", ctx)
			return
		}

		// Extract the token
		token := authHeader[7:]
		if token == "" {
			no("Invalid Authorization header, empty token", ctx)
			return
		}

		// Make sure the token is valid (check for judge in database)
		state := GetState(ctx)
		judge, err := database.FindJudgeByToken(state.Db, token)
		if err != nil {
			ctx.AbortWithStatusJSON(500, gin.H{"error": fmt.Sprintf("Error finding judge in database: %s", err.Error())})
			return
		}
		if judge == nil {
			no("Invalid Authorization header, no judge with provided token", ctx)
			return
		}

		// Success! - set judge in context
		ctx.Set("judge", judge)
		ctx.Next()
	}
}

// Authenticate Admin with Basic auth
func AuthenticateAdmin() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		username, password, ok := ctx.Request.BasicAuth()
		if !ok {
			no("Authorization header required with Basic auth", ctx)
			return
		}

		adminPassword := config.GetEnv("JURY_ADMIN_PASSWORD")
		// Username should be "admin" and password should be the admin password
		if username != "admin" || subtle.ConstantTimeCompare([]byte(password), []byte(adminPassword)) != 1 {
			no("Invalid Authorization header, incorrect credentials", ctx)
			return
		}

		ctx.Next()
	}
}

// When auth invalid, send a 401 error
func no(msg string, ctx *gin.Context) {
	ctx.AbortWithStatusJSON(401, gin.H{"error": msg})
}
