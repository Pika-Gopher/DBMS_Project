// Command audit-applications performs a read-only preflight for a potential
// unique student/job application index. It never creates an index or writes data.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func main() {
	database := flag.String("database", "", "database to audit (required)")
	flag.Parse()
	if *database == "" || os.Getenv("MONGO_URI") == "" {
		log.Fatal("provide -database and MONGO_URI")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(os.Getenv("MONGO_URI")))
	if err != nil {
		log.Fatal("cannot initialize database connection")
	}
	defer client.Disconnect(context.Background())
	collection := client.Database(*database).Collection("applications")
	// Count malformed documents separately; never print student or job IDs.
	validIDs := bson.M{"$and": bson.A{
		bson.M{"$eq": bson.A{bson.M{"$type": "$student_id"}, "objectId"}},
		bson.M{"$eq": bson.A{bson.M{"$type": "$job_id"}, "objectId"}},
	}}
	invalid, err := collection.CountDocuments(ctx, bson.M{"$expr": bson.M{"$not": bson.A{validIDs}}})
	if err != nil {
		log.Fatal("could not audit application identifiers")
	}
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"$expr": validIDs}}},
		{{Key: "$group", Value: bson.M{"_id": bson.M{"student": "$student_id", "job": "$job_id"}, "count": bson.M{"$sum": 1}}}},
		{{Key: "$match", Value: bson.M{"count": bson.M{"$gt": 1}}}},
		{{Key: "$group", Value: bson.M{"_id": nil, "groups": bson.M{"$sum": 1}, "extra": bson.M{"$sum": bson.M{"$subtract": bson.A{"$count", 1}}}}}},
	}
	cursor, err := collection.Aggregate(ctx, pipeline)
	if err != nil {
		log.Fatal("could not audit duplicate applications")
	}
	defer cursor.Close(ctx)
	var summary []struct {
		Groups int64 `bson:"groups"`
		Extra  int64 `bson:"extra"`
	}
	if err := cursor.All(ctx, &summary); err != nil {
		log.Fatal("could not read audit results")
	}
	var groups, extra int64
	if len(summary) > 0 {
		groups, extra = summary[0].Groups, summary[0].Extra
	}
	fmt.Printf("Invalid identifier records: %d\nDuplicate student/job groups: %d\nExtra application records: %d\n", invalid, groups, extra)
	if invalid > 0 || groups > 0 {
		fmt.Println("Review and resolve these records before planning a unique index.")
		return
	}
	fmt.Println("No issues found in this snapshot. This does not guarantee index creation will succeed if data changes.")
}
