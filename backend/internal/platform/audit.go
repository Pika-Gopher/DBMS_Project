package platform

import (
	"context"
	"errors"
	"sort"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

var ErrAdminTargetNotFound = errors.New("target not found")

// AuditedAdminUpdate commits a controlled field update and its audit record in
// one MongoDB transaction. The audit contains field names, never field values.
func AuditedAdminUpdate(ctx context.Context, db *mongo.Database, collection string, target, actor primitive.ObjectID, fields bson.M) error {
	return AuditedAdminUpdateWith(ctx, db, collection, target, actor, fields, nil)
}

// AuditedAdminUpdateWith permits a domain-owned transactional side effect.
func AuditedAdminUpdateWith(ctx context.Context, db *mongo.Database, collection string, target, actor primitive.ObjectID, fields bson.M, sideEffect func(mongo.SessionContext) error) error {
	if len(fields) == 0 {
		return errors.New("no changes supplied")
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	session, err := db.Client().StartSession()
	if err != nil {
		return err
	}
	defer session.EndSession(ctx)
	_, err = session.WithTransaction(ctx, func(tx mongo.SessionContext) (interface{}, error) {
		result, err := db.Collection(collection).UpdateOne(tx, bson.M{"_id": target}, bson.M{"$set": fields})
		if err != nil {
			return nil, err
		}
		if result.MatchedCount == 0 {
			return nil, ErrAdminTargetNotFound
		}
		if sideEffect != nil {
			if err := sideEffect(tx); err != nil {
				return nil, err
			}
		}
		_, err = db.Collection("audit_logs").InsertOne(tx, bson.M{"_id": primitive.NewObjectID(), "actor_id": actor, "target_id": target, "resource": collection, "fields": keys, "action": "update", "at": time.Now().UTC()})
		return nil, err
	})
	return err
}
