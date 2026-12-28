package communication

import (
	"backend/models"
	"context"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"log"
	"net/http"
	"time"
)

type StudentNotificationHandler struct{ UserCollection *mongo.Collection }

func NewStudentNotificationHandler(db *mongo.Database) *StudentNotificationHandler {
	return &StudentNotificationHandler{UserCollection: db.Collection("users")}
}

func (sc *StudentNotificationHandler) GetMyNotifications(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	userIDHex, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	studentID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	var user models.User
	err = sc.UserCollection.FindOne(ctx, bson.M{
		"_id":  studentID,
		"role": "student",
	}).Decode(&user)

	if err != nil {
		if err == mongo.ErrNoDocuments {
			c.JSON(http.StatusNotFound, gin.H{"error": "Student not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch notifications"})
		return
	}

	notifications := user.Notifications
	if Enabled() {
		notifications, err = New(sc.UserCollection.Database()).List(ctx, studentID)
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
	})

	go func(uid primitive.ObjectID) {
		ctxUp, cancelUp := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancelUp()
		if Enabled() {
			if err := New(sc.UserCollection.Database()).MarkRead(ctxUp, uid); err != nil {
				log.Printf("Failed to mark notifications read: %v", err)
			}
			return
		}

		filter := bson.M{"_id": uid, "role": "student"}

		update := bson.M{"$set": bson.M{"notifications.$[elem].isRead": true}}

		opts := options.Update().SetArrayFilters(options.ArrayFilters{Filters: []interface{}{bson.M{"elem.isRead": false}}})

		res, err := sc.UserCollection.UpdateOne(ctxUp, filter, update, opts)
		if err != nil {
			log.Printf("Failed to mark notifications read for user %s: %v", uid.Hex(), err)
			return
		}
		if res.MatchedCount == 0 {
			log.Printf("No matching student document found when marking notifications read for user %s", uid.Hex())
			return
		}
		log.Printf("Marked %d notification(s) as read for user %s", res.ModifiedCount, uid.Hex())
	}(studentID)
}
