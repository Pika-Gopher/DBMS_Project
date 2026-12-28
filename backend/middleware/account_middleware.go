package middleware

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// CurrentAccount prevents deleted or role-changed accounts from using stale tokens.
func CurrentAccount(users *mongo.Collection) gin.HandlerFunc {
	return func(c *gin.Context) {
		value, ok := c.Get("userID")
		subject, valid := value.(string)
		role, roleOK := c.Get("userRole")
		if !ok || !valid || !roleOK {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid token claims"})
			return
		}
		id, err := primitive.ObjectIDFromHex(subject)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid token claims"})
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		var account struct {
			Role              string              `bson:"role"`
			CredentialVersion *primitive.ObjectID `bson:"credentialVersion"`
		}
		err = users.FindOne(ctx, bson.M{"_id": id}, options.FindOne().SetProjection(bson.M{"role": 1, "credentialVersion": 1})).Decode(&account)
		if errors.Is(err, mongo.ErrNoDocuments) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Account not found"})
			return
		}
		if err != nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "Unable to verify account"})
			return
		}
		if account.Role != role {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Account role has changed; sign in again"})
			return
		}
		if account.CredentialVersion != nil {
			version, ok := c.Get("credentialVersion")
			if !ok || version != account.CredentialVersion.Hex() {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Credentials changed; sign in again"})
				return
			}
		}
		c.Next()
	}
}

func MatchRoleParameter() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, ok := c.Get("userRole")
		if !ok || c.Param("role") != role {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "You are not authorized to access this role's data"})
			return
		}
		c.Next()
	}
}
