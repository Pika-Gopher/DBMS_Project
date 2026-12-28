package identity

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

// TPODepartment resolves the scope from the authenticated account.
func TPODepartment(c *gin.Context, ctx context.Context, users *mongo.Collection) (string, bool) {
	value, exists := c.Get("userID")
	userID, ok := value.(string)
	if !exists || !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return "", false
	}
	id, err := primitive.ObjectIDFromHex(userID)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid user ID"})
		return "", false
	}
	var tpo struct {
		Department *string `bson:"department"`
	}
	if err := users.FindOne(ctx, bson.M{"_id": id, "role": "tpo"}).Decode(&tpo); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			c.JSON(http.StatusNotFound, gin.H{"error": "TPO not found"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch TPO"})
		}
		return "", false
	}
	if tpo.Department == nil || strings.TrimSpace(*tpo.Department) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "TPO department not set; cannot fetch students"})
		return "", false
	}
	return *tpo.Department, true
}
