package identity

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/mongo"
)

// NewLoginHandler constructs the identity module's public login endpoint.
func NewLoginHandler(db *mongo.Database, secret string) gin.HandlerFunc {
	service := loginService{users: mongoUsers{collection: db.Collection("users")}, secret: []byte(secret)}
	return loginHandler(service)
}

func loginHandler(service loginService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Email    string `json:"email" binding:"required,email"`
			Password string `json:"password" binding:"required,min=6"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()
		user, token, err := service.login(ctx, req.Email, req.Password)
		if err == ErrInvalidCredentials {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid email or password"})
			return
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not generate token"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"token": token, "user": gin.H{
			"id": user.ID, "firstName": user.FirstName, "email": user.Email, "role": user.Role,
		}})
	}
}
