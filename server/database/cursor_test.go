package database

import (
	"context"
	"errors"
	"testing"

	"server/models"
)

type fakeCursor struct {
	next   func() bool
	decode func(any) error
	err    error
}

func (f *fakeCursor) Next(context.Context) bool {
	return f.next != nil && f.next()
}

func (f *fakeCursor) Decode(v any) error {
	if f.decode != nil {
		return f.decode(v)
	}
	return nil
}

func (f *fakeCursor) Err() error { return f.err }

func TestCollectCursor(t *testing.T) {
	t.Run("collects all documents in order", func(t *testing.T) {
		docs := []models.Judge{{Code: "11111111"}, {Code: "22222222"}}
		i := 0
		c := &fakeCursor{
			next: func() bool {
				if i >= len(docs) {
					return false
				}
				i++
				return true
			},
			decode: func(v any) error {
				*(v.(*models.Judge)) = docs[i-1]
				return nil
			},
		}

		got, err := collectCursor[models.Judge](context.Background(), c)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != len(docs) {
			t.Fatalf("got %d judges, want %d", len(got), len(docs))
		}
		for j := range docs {
			if got[j].Code != docs[j].Code {
				t.Fatalf("judge %d code = %q, want %q", j, got[j].Code, docs[j].Code)
			}
		}
	})

	t.Run("empty cursor returns non-nil empty slice", func(t *testing.T) {
		got, err := collectCursor[models.Judge](context.Background(), &fakeCursor{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil || len(got) != 0 {
			t.Fatalf("got %#v, want non-nil empty slice", got)
		}
	})

	t.Run("returns decode error", func(t *testing.T) {
		decodeErr := errors.New("decode failed")
		next := false
		c := &fakeCursor{
			next: func() bool {
				if next {
					return false
				}
				next = true
				return true
			},
			decode: func(any) error { return decodeErr },
		}

		if _, err := collectCursor[models.Judge](context.Background(), c); !errors.Is(err, decodeErr) {
			t.Fatalf("collectCursor error = %v, want %v", err, decodeErr)
		}
	})

	t.Run("returns cursor error after iteration", func(t *testing.T) {
		cursorErr := errors.New("cursor failed")
		c := &fakeCursor{err: cursorErr}

		if _, err := collectCursor[models.Judge](context.Background(), c); !errors.Is(err, cursorErr) {
			t.Fatalf("collectCursor error = %v, want %v", err, cursorErr)
		}
	})
}

func TestDecodeAggregate(t *testing.T) {
	t.Run("decodes first document", func(t *testing.T) {
		want := models.JudgeStats{Num: 4, AvgSeen: 2.5, NumActive: 3}
		c := &fakeCursor{
			next:   func() bool { return true },
			decode: func(v any) error { *(v.(*models.JudgeStats)) = want; return nil },
		}

		got, err := decodeAggregate(context.Background(), c, models.JudgeStats{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != want {
			t.Fatalf("decodeAggregate() = %+v, want %+v", got, want)
		}
	})

	t.Run("empty cursor returns fallback", func(t *testing.T) {
		got, err := decodeAggregate(context.Background(), &fakeCursor{}, models.ProjectStats{Num: 7})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != (models.ProjectStats{Num: 7}) {
			t.Fatalf("decodeAggregate() = %+v, want fallback", got)
		}
	})

	t.Run("returns decode error", func(t *testing.T) {
		decodeErr := errors.New("bad document")
		c := &fakeCursor{
			next:   func() bool { return true },
			decode: func(any) error { return decodeErr },
		}

		if _, err := decodeAggregate(context.Background(), c, models.JudgeStats{}); !errors.Is(err, decodeErr) {
			t.Fatalf("decodeAggregate error = %v, want %v", err, decodeErr)
		}
	})

	t.Run("returns cursor error when no document is returned", func(t *testing.T) {
		cursorErr := errors.New("aggregation failed")
		c := &fakeCursor{err: cursorErr}

		if _, err := decodeAggregate(context.Background(), c, models.JudgeStats{}); !errors.Is(err, cursorErr) {
			t.Fatalf("decodeAggregate error = %v, want %v", err, cursorErr)
		}
	})
}
