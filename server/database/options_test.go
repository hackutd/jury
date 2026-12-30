package database

import (
	"reflect"
	"testing"

	"server/models"
)

func TestNormalizeOptions(t *testing.T) {
	t.Run("fills nils with empty values", func(t *testing.T) {
		opts := &models.Options{}
		normalizeOptions(opts)

		if opts.Tracks == nil || opts.TrackViews == nil || opts.GroupSizes == nil ||
			opts.GroupNames == nil || opts.IgnoreTracks == nil || opts.TrackQRCodes == nil {
			t.Fatalf("normalizeOptions left nil fields: %+v", opts)
		}
		if len(opts.Tracks) != 0 || len(opts.TrackViews) != 0 || len(opts.GroupSizes) != 0 ||
			len(opts.GroupNames) != 0 || len(opts.IgnoreTracks) != 0 || len(opts.TrackQRCodes) != 0 {
			t.Fatalf("normalizeOptions should produce empty values: %+v", opts)
		}
	})

	t.Run("preserves existing values", func(t *testing.T) {
		opts := &models.Options{
			Tracks:       []string{"AI"},
			TrackViews:   []int64{2},
			GroupSizes:   []int64{10, 20},
			GroupNames:   []string{"A", "B"},
			IgnoreTracks: []string{"ignored"},
			TrackQRCodes: map[string]string{"AI": "code"},
		}
		before := *opts
		normalizeOptions(opts)
		if !reflect.DeepEqual(*opts, before) {
			t.Fatalf("normalizeOptions changed existing values: got %+v, want %+v", *opts, before)
		}
	})
}
