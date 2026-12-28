// Package communication owns notification storage for the collection-based backend.
package communication

import (
	"context"
	"os"
	"strings"

	"backend/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

// Enabled stays off until legacy notifications are backfilled and writers are switched.
func Enabled() bool { return strings.EqualFold(os.Getenv("NOTIFICATIONS_COLLECTION_ENABLED"), "true") }

type Repository struct{ collection *mongo.Collection }

func New(db *mongo.Database) *Repository {
	return &Repository{collection: db.Collection("notifications")}
}

func (r *Repository) Send(ctx context.Context, recipients []primitive.ObjectID, notification models.Notification) (int64, error) {
	if len(recipients) == 0 {
		return 0, nil
	}
	unique := make(map[primitive.ObjectID]bool, len(recipients))
	var operations []mongo.WriteModel
	for _, recipient := range recipients {
		if unique[recipient] {
			continue
		}
		unique[recipient] = true
		id := bson.D{{Key: "recipient", Value: recipient}, {Key: "notification", Value: notification.ID}}
		doc := bson.M{"_id": id, "recipient_id": recipient, "notification": notification}
		operations = append(operations, mongo.NewUpdateOneModel().SetFilter(bson.M{"_id": id}).SetUpdate(bson.M{"$setOnInsert": doc}).SetUpsert(true))
	}
	result, err := r.collection.BulkWrite(ctx, operations)
	if err != nil {
		return 0, err
	}
	return result.UpsertedCount, nil
}

func (r *Repository) List(ctx context.Context, recipient primitive.ObjectID) ([]models.Notification, error) {
	cursor, err := r.collection.Find(ctx, bson.M{"recipient_id": recipient})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var rows []struct {
		Notification models.Notification `bson:"notification"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return nil, err
	}
	notifications := make([]models.Notification, 0, len(rows))
	for _, row := range rows {
		notifications = append(notifications, row.Notification)
	}
	return notifications, nil
}

func (r *Repository) MarkRead(ctx context.Context, recipient primitive.ObjectID) error {
	_, err := r.collection.UpdateMany(ctx, bson.M{"recipient_id": recipient, "notification.isRead": false}, bson.M{"$set": bson.M{"notification.isRead": true}})
	return err
}
