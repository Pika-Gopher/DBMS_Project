package communication

import (
	"backend/models"
	"context"
	"fmt"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"time"
)

type AnnouncementService struct{ userCollection *mongo.Collection }

func NewAnnouncementService(db *mongo.Database) *AnnouncementService {
	return &AnnouncementService{userCollection: db.Collection("users")}
}
func (as *AnnouncementService) SendAnnouncement(subject, message string, targets []string) error {

	filter := map[string]interface{}{"role": map[string]interface{}{"$in": []string{"student", "tpo"}}}
	ctx := context.TODO()
	cursor, err := as.userCollection.Find(ctx, filter)
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)
	var updates []mongo.WriteModel
	var sent int
	for cursor.Next(ctx) {
		var user map[string]interface{}
		if err := cursor.Decode(&user); err != nil {
			continue
		}
		if Enabled() {
			id, ok := user["_id"].(primitive.ObjectID)
			if !ok {
				continue
			}
			notification := models.Notification{ID: primitive.NewObjectID(), Subject: subject, Message: message, CreatedAt: time.Now()}
			if _, err := New(as.userCollection.Database()).Send(ctx, []primitive.ObjectID{id}, notification); err != nil {
				return err
			}
			sent++
			continue
		}
		notif := map[string]interface{}{
			"_id":       primitive.NewObjectID(),
			"subject":   subject,
			"message":   message,
			"isRead":    false,
			"createdAt": time.Now(),
		}
		update := mongo.NewUpdateOneModel()
		update.SetFilter(map[string]interface{}{"_id": user["_id"]})
		update.SetUpdate(map[string]interface{}{"$push": map[string]interface{}{"notifications": notif}})
		updates = append(updates, update)
	}
	if Enabled() && sent > 0 {
		return cursor.Err()
	}
	if len(updates) == 0 {
		return fmt.Errorf("No users found to send announcement")
	}
	_, err = as.userCollection.BulkWrite(ctx, updates)
	return err
}
