package database

import (
	"context"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/writeconcern"
)

// WithTransaction runs a function with a transaction,
// returning only an error if the transaction fails.
func WithTransaction(db *mongo.Database, fn func(mongo.SessionContext) error) error {
	wc := writeconcern.Majority()
	txnOptions := options.Transaction().SetWriteConcern(wc)

	session, err := db.Client().StartSession()
	if err != nil {
		return err
	}
	defer session.EndSession(context.Background())

	wrappedFn := func(sc mongo.SessionContext) (interface{}, error) {
		return nil, fn(sc)
	}

	_, err = session.WithTransaction(context.Background(), wrappedFn, txnOptions)
	return err
}

// WithTransactionItem runs a function with a transaction, returning the result of the function
// and an error if the transaction fails.
func WithTransactionItem(db *mongo.Database, fn func(mongo.SessionContext) (any, error)) (any, error) {
	wc := writeconcern.Majority()
	txnOptions := options.Transaction().SetWriteConcern(wc)

	session, err := db.Client().StartSession()
	if err != nil {
		return nil, err
	}
	defer session.EndSession(context.Background())

	return session.WithTransaction(context.Background(), fn, txnOptions)
}

// cursor is the subset of *mongo.Cursor used by the helpers below, allowing
// cursor handling to be unit tested without a database.
type cursor interface {
	Next(context.Context) bool
	Decode(any) error
	Err() error
}

// collectCursor decodes every document in cursor into a new value of type T.
func collectCursor[T any](ctx context.Context, c cursor) ([]*T, error) {
	items := make([]*T, 0)
	for c.Next(ctx) {
		var item T
		if err := c.Decode(&item); err != nil {
			return nil, err
		}
		items = append(items, &item)
	}
	if err := c.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// decodeAggregate decodes the first document in cursor, returning empty when
// the aggregation produced no documents.
func decodeAggregate[T any](ctx context.Context, c cursor, empty T) (T, error) {
	if c.Next(ctx) {
		var result T
		if err := c.Decode(&result); err != nil {
			return empty, err
		}
		return result, nil
	}
	if err := c.Err(); err != nil {
		return empty, err
	}
	return empty, nil
}
