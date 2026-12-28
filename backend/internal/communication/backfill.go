package communication

import (
	"context"
	"errors"

	"backend/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Backfill requires all legacy writes and mark-read operations to be stopped.
// It never removes source data. A mismatch stops the migration for review.
func Backfill(ctx context.Context, db *mongo.Database, apply bool) (int64, int64, error) {
	return inspectBackfill(ctx, db, apply, false)
}

// VerifyBackfill compares every source notification with its destination and
// rejects extra destination records. Writers must remain stopped throughout.
func VerifyBackfill(ctx context.Context, db *mongo.Database) (int64, int64, error) {
	return inspectBackfill(ctx, db, false, true)
}

func inspectBackfill(ctx context.Context, db *mongo.Database, apply, verify bool) (int64, int64, error) {
	cursor, err := db.Collection("users").Find(ctx, bson.M{"notifications": bson.M{"$exists": true, "$ne": nil}}, options.Find().SetProjection(bson.M{"_id": 1, "notifications": 1}))
	if err != nil {
		return 0, 0, err
	}
	defer cursor.Close(ctx)
	var users, count int64
	for cursor.Next(ctx) {
		var user struct {
			ID            primitive.ObjectID    `bson:"_id"`
			Notifications []models.Notification `bson:"notifications"`
		}
		if err := cursor.Decode(&user); err != nil || user.ID.IsZero() {
			return users, count, errors.New("invalid user or notification data")
		}
		users++
		seen := map[primitive.ObjectID]bool{}
		for _, notification := range user.Notifications {
			if notification.ID.IsZero() || seen[notification.ID] {
				return users, count, errors.New("missing or duplicate notification ID")
			}
			seen[notification.ID] = true
			count++
			if !apply && !verify {
				continue
			}
			if apply {
				if _, err := New(db).Send(ctx, []primitive.ObjectID{user.ID}, notification); err != nil {
					return users, count, err
				}
			}
			id := bson.D{{Key: "recipient", Value: user.ID}, {Key: "notification", Value: notification.ID}}
			var copied struct {
				RecipientID  primitive.ObjectID  `bson:"recipient_id"`
				Notification models.Notification `bson:"notification"`
			}
			if err := db.Collection("notifications").FindOne(ctx, bson.M{"_id": id}).Decode(&copied); err != nil {
				return users, count, err
			}
			if copied.RecipientID != user.ID || copied.Notification.ID != notification.ID || copied.Notification.Subject != notification.Subject || copied.Notification.Message != notification.Message || copied.Notification.IsRead != notification.IsRead || !copied.Notification.CreatedAt.Equal(notification.CreatedAt) {
				return users, count, errors.New("copied notification differs from source")
			}
		}
	}
	if err := cursor.Err(); err != nil {
		return users, count, err
	}
	if verify {
		total, err := db.Collection("notifications").CountDocuments(ctx, bson.M{})
		if err != nil {
			return users, count, err
		}
		if total != count {
			return users, count, errors.New("notification collection count differs from source")
		}
	}
	return users, count, nil
}
