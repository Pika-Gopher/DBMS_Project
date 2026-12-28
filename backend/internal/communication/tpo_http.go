package communication

import (
	"backend/internal/identity"
	"backend/models"
	"context"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"net/http"
	"time"
)

type TPOHandler struct{ UserCollection *mongo.Collection }

func NewTPOHandler(db *mongo.Database) *TPOHandler {
	return &TPOHandler{UserCollection: db.Collection("users")}
}
func (dc *TPOHandler) SendNotification(c *gin.Context) {
	type NotificationRequest struct {
		Subject    string   `json:"subject" binding:"required"`
		Message    string   `json:"message" binding:"required"`
		StudentIDs []string `json:"studentIds" binding:"required"`
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	var req NotificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}

	if len(req.StudentIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "At least one student ID must be provided"})
		return
	}

	var studentObjectIDs []primitive.ObjectID
	for _, idStr := range req.StudentIDs {
		objectID, err := primitive.ObjectIDFromHex(idStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid student ID format: " + idStr})
			return
		}
		studentObjectIDs = append(studentObjectIDs, objectID)
	}

	notification := models.Notification{
		ID:        primitive.NewObjectID(),
		Subject:   req.Subject,
		Message:   req.Message,
		IsRead:    false,
		CreatedAt: time.Now(),
	}

	filter := bson.M{
		"_id":        bson.M{"$in": studentObjectIDs},
		"role":       "student",
		"department": department,
	}

	update := bson.M{
		"$push": bson.M{
			"notifications": notification,
		},
	}

	var modifiedCount int64
	if Enabled() {
		cursor, err := dc.UserCollection.Find(ctx, filter, options.Find().SetProjection(bson.M{"_id": 1}))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send notifications"})
			return
		}
		var recipients []struct {
			ID primitive.ObjectID `bson:"_id"`
		}
		err = cursor.All(ctx, &recipients)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send notifications"})
			return
		}
		ids := make([]primitive.ObjectID, 0, len(recipients))
		for _, recipient := range recipients {
			ids = append(ids, recipient.ID)
		}
		modifiedCount, err = New(dc.UserCollection.Database()).Send(ctx, ids, notification)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send notifications"})
			return
		}
	} else {
		result, err := dc.UserCollection.UpdateMany(ctx, filter, update)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send notifications"})
			return
		}
		modifiedCount = result.ModifiedCount
	}

	if modifiedCount != int64(len(req.StudentIDs)) {
		c.JSON(http.StatusPartialContent, gin.H{
			"message":         "Notification sent with warnings",
			"recipientsCount": modifiedCount,
			"requestedCount":  len(req.StudentIDs),
			"notificationId":  notification.ID,
			"warning":         "Some student IDs were not found or are not students",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":         "Notification sent successfully",
		"recipientsCount": modifiedCount,
		"notificationId":  notification.ID,
	})
}

func (dc *TPOHandler) PreviewNotification(c *gin.Context) {
	type PreviewRequest struct {
		Subject    string   `json:"subject" binding:"required"`
		Message    string   `json:"message" binding:"required"`
		StudentIDs []string `json:"studentIds" binding:"required"`
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	var req PreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}

	if len(req.StudentIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "At least one student ID must be provided"})
		return
	}

	var studentObjectIDs []primitive.ObjectID
	for _, idStr := range req.StudentIDs {
		objectID, err := primitive.ObjectIDFromHex(idStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid student ID format: " + idStr})
			return
		}
		studentObjectIDs = append(studentObjectIDs, objectID)
	}

	filter := bson.M{
		"_id":        bson.M{"$in": studentObjectIDs},
		"role":       "student",
		"department": department,
	}

	recipientCount, err := dc.UserCollection.CountDocuments(ctx, filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to count recipients"})
		return
	}

	cursor, err := dc.UserCollection.Find(ctx, filter, options.Find().SetProjection(bson.M{
		"firstName":  1,
		"lastName":   1,
		"email":      1,
		"rollNumber": 1,
		"department": 1,
	}))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch student details"})
		return
	}

	var students []bson.M
	if err = cursor.All(ctx, &students); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode student details"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"preview": gin.H{
			"subject":           req.Subject,
			"message":           req.Message,
			"recipientCount":    recipientCount,
			"requestedCount":    len(req.StudentIDs),
			"students":          students,
			"estimatedDelivery": "Immediate",
		},
	})
}

func (dc *TPOHandler) GetNotificationHistory(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	pipeline := []bson.M{
		{
			"$match": bson.M{"role": "student", "department": department},
		},
		{
			"$unwind": "$notifications",
		},
		{
			"$group": bson.M{
				"_id":     "$notifications._id",
				"subject": bson.M{"$first": "$notifications.subject"},
				"message": bson.M{"$first": "$notifications.message"},
				"sentAt":  bson.M{"$first": "$notifications.createdAt"},
				"recipients": bson.M{
					"$push": bson.M{
						"studentId":  "$_id",
						"name":       bson.M{"$concat": []interface{}{"$firstName", " ", "$lastName"}},
						"email":      "$email",
						"department": "$department",
						"isRead":     "$notifications.isRead",
					},
				},
				"recipientCount": bson.M{"$sum": 1},
			},
		},
		{
			"$sort": bson.M{"sentAt": -1},
		},
		{
			"$limit": 50,
		},
	}

	collection := dc.UserCollection
	if Enabled() {
		collection = dc.UserCollection.Database().Collection("notifications")
		pipeline = []bson.M{
			{"$lookup": bson.M{"from": "users", "localField": "recipient_id", "foreignField": "_id", "as": "recipient"}},
			{"$unwind": "$recipient"},
			{"$match": bson.M{"recipient.role": "student", "recipient.department": department}},
			{"$group": bson.M{
				"_id": "$notification._id", "subject": bson.M{"$first": "$notification.subject"},
				"message": bson.M{"$first": "$notification.message"}, "sentAt": bson.M{"$first": "$notification.createdAt"},
				"recipients":     bson.M{"$push": bson.M{"studentId": "$recipient._id", "name": bson.M{"$concat": []interface{}{"$recipient.firstName", " ", "$recipient.lastName"}}, "email": "$recipient.email", "department": "$recipient.department", "isRead": "$notification.isRead"}},
				"recipientCount": bson.M{"$sum": 1},
			}},
			{"$sort": bson.M{"sentAt": -1}}, {"$limit": 50},
		}
	}
	cursor, err := collection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch notification history"})
		return
	}

	var notificationHistory []bson.M
	if err = cursor.All(ctx, &notificationHistory); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode notification history"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"notifications": notificationHistory,
		"total":         len(notificationHistory),
	})
}
