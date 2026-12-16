package database

import (
	"context"
	"fmt"
	"log"
	"server/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// InitDb initializes the database connection to MongoDB.
// This will proactively panic if any step of the connection protocol breaks
func InitDb() *mongo.Database {
	// Use the SetServerAPIOptions() method to set the Stable API version to 1
	serverAPI := options.ServerAPI(options.ServerAPIVersion1)
	opts := options.Client().ApplyURI(config.GetEnv("MONGODB_URI")).SetServerAPIOptions(serverAPI)

	// Create a new client and connect to server
	client, err := mongo.Connect(context.Background(), opts)
	if err != nil {
		log.Fatalf("Could not connect to database: %s", err.Error())
	}

	// Send ping to confirm successful connections
	var result bson.M
	if err := client.Database("admin").RunCommand(context.Background(), bson.D{{Key: "ping", Value: 1}}).Decode(&result); err != nil {
		log.Fatalf("Error pinging database: %s\n", err.Error())
	}
	fmt.Println("Successfully connected to database!")

	dbName := config.GetOptEnv("MONGODB_DB_NAME", "jury")
	db := client.Database(dbName)
	if err := createIndexes(db); err != nil {
		log.Fatalf("Error creating database indexes: %s", err.Error())
	}
	return db
}

// createIndexes creates MongoDB indexes used by common query paths.
// It is idempotent and skips the unique judge code index when existing data
// contains duplicates, to avoid crashing startup on legacy databases.
func createIndexes(db *mongo.Database) error {
	ctx := context.Background()

	if err := createJudgeIndexes(ctx, db); err != nil {
		return err
	}
	if err := createProjectIndexes(ctx, db); err != nil {
		return err
	}
	if err := createFlagIndexes(ctx, db); err != nil {
		return err
	}
	return nil
}

func createJudgeIndexes(ctx context.Context, db *mongo.Database) error {
	models := []mongo.IndexModel{
		{Keys: bson.D{{Key: "track", Value: 1}, {Key: "group", Value: 1}}},
	}

	// Token index: unique for non-empty tokens only (pre-login judges have "").
	if _, err := db.Collection("judges").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "token", Value: 1}},
		Options: options.Index().
			SetUnique(true).
			SetPartialFilterExpression(bson.M{"token": bson.M{"$type": "string", "$gt": ""}}),
	}); err != nil {
		return fmt.Errorf("create judges token index: %w", err)
	}

	// Code index: unique, but skip if legacy duplicates exist.
	hasDupes, err := hasDuplicateJudgeCodes(ctx, db)
	if err != nil {
		return err
	}
	if hasDupes {
		log.Println("WARNING: duplicate judge codes detected; skipping unique judges.code index")
	} else {
		models = append(models, mongo.IndexModel{
			Keys:    bson.D{{Key: "code", Value: 1}},
			Options: options.Index().SetUnique(true),
		})
	}

	if _, err := db.Collection("judges").Indexes().CreateMany(ctx, models); err != nil {
		return fmt.Errorf("create judges indexes: %w", err)
	}
	return nil
}

func hasDuplicateJudgeCodes(ctx context.Context, db *mongo.Database) (bool, error) {
	cursor, err := db.Collection("judges").Aggregate(ctx, mongo.Pipeline{
		{{Key: "$group", Value: bson.M{"_id": "$code", "count": bson.M{"$sum": 1}}}},
		{{Key: "$match", Value: bson.M{"count": bson.M{"$gt": 1}}}},
		{{Key: "$limit", Value: 1}},
	})
	if err != nil {
		return false, fmt.Errorf("check duplicate judge codes: %w", err)
	}
	defer cursor.Close(ctx)
	return cursor.Next(ctx), cursor.Err()
}

func createProjectIndexes(ctx context.Context, db *mongo.Database) error {
	if _, err := db.Collection("projects").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "active", Value: 1}, {Key: "group", Value: 1}}},
		{Keys: bson.D{{Key: "location", Value: 1}}},
	}); err != nil {
		return fmt.Errorf("create projects indexes: %w", err)
	}
	return nil
}

func createFlagIndexes(ctx context.Context, db *mongo.Database) error {
	if _, err := db.Collection("flags").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "judge_id", Value: 1}}},
		{Keys: bson.D{{Key: "project_id", Value: 1}}},
	}); err != nil {
		return fmt.Errorf("create flags indexes: %w", err)
	}
	return nil
}
