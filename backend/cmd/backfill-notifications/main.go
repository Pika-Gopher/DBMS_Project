// Command backfill-notifications copies embedded notifications without deleting
// them. Run only with notification writes and read-marking stopped; see REFACTOR.md.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"backend/internal/communication"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func main() {
	database := flag.String("database", "", "database to inspect or backfill")
	apply := flag.Bool("apply", false, "copy notifications (requires stopped writers)")
	verify := flag.Bool("verify", false, "compare source and destination (requires stopped writers)")
	flag.Parse()
	if *database == "" || os.Getenv("MONGO_URI") == "" {
		log.Fatal("provide -database and MONGO_URI")
	}
	if *apply && *verify {
		log.Fatal("choose either -apply or -verify")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(os.Getenv("MONGO_URI")))
	if err != nil {
		log.Fatal("cannot initialize database connection")
	}
	defer client.Disconnect(context.Background())
	var users, count int64
	if *verify {
		users, count, err = communication.VerifyBackfill(ctx, client.Database(*database))
	} else {
		users, count, err = communication.Backfill(ctx, client.Database(*database), *apply)
	}
	if err != nil {
		log.Fatal("notification scan or copy failed; no cutover is safe")
	}
	if *apply {
		index := mongo.IndexModel{Keys: bson.D{{Key: "recipient_id", Value: 1}}, Options: options.Index().SetName("notifications_by_recipient")}
		if _, err := client.Database(*database).Collection("notifications").Indexes().CreateOne(ctx, index); err != nil {
			log.Fatal("notification index creation failed; no cutover is safe")
		}
	}
	fmt.Printf("Scanned %d users and %d notifications; copy: %t; verified: %t\n", users, count, *apply, *verify)
	fmt.Println("Keep writes stopped until cutover; source records were not deleted.")
}
