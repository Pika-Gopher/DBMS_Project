package communication

import (
	"backend/models"
	"context"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"net/http"
	"time"
)

type RecruiterNotificationHandler struct{ UserCollection *mongo.Collection }

func NewRecruiterNotificationHandler(db *mongo.Database) *RecruiterNotificationHandler {
	return &RecruiterNotificationHandler{UserCollection: db.Collection("users")}
}

func (dc *RecruiterNotificationHandler) GetRecruiterNotifications(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	userIDHex, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	recruiterID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	var recruiter models.User
	err = dc.UserCollection.FindOne(ctx, bson.M{
		"_id":  recruiterID,
		"role": "rec",
	}).Decode(&recruiter)

	if err != nil {
		if err == mongo.ErrNoDocuments {
			c.JSON(http.StatusNotFound, gin.H{"error": "Recruiter not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch notifications"})
		return
	}

	notifications := recruiter.Notifications
	if Enabled() {
		notifications, err = New(dc.UserCollection.Database()).List(ctx, recruiterID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch notifications"})
			return
		}
	}
	if notifications == nil {
		notifications = []models.Notification{}
	}

	c.JSON(http.StatusOK, gin.H{
		"notifications": notifications,
		"count":         len(notifications),
		"recruiter": gin.H{
			"id":      recruiter.ID,
			"name":    recruiter.FirstName + " " + recruiter.LastName,
			"company": recruiter.CompanyID,
		},
	})
}
