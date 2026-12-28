// Command create-application-index installs the unique student/job constraint.
// Run the read-only audit and resolve any problems before executing it.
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
	database := flag.String("database", "", "database to migrate (required)")
	flag.Parse()
	uri := os.Getenv("MONGO_URI")
	if *database == "" || uri == "" {
		log.Fatal("provide -database and MONGO_URI")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		log.Fatal("cannot initialize database connection")
	}
	defer client.Disconnect(context.Background())
	index := mongo.IndexModel{
		Keys:    bson.D{{Key: "student_id", Value: 1}, {Key: "job_id", Value: 1}},
		Options: options.Index().SetName("unique_student_job").SetUnique(true),
	}
	name, err := client.Database(*database).Collection("applications").Indexes().CreateOne(ctx, index)
	if err != nil {
		log.Fatal("index creation failed; check database connectivity, permissions, existing indexes and duplicate data")
	}
	fmt.Printf("Application index ready: %s\n", name)
}
