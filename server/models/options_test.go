package models

import (
	"reflect"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
)

func TestNewOptionsInvariants(t *testing.T) {
	opts := NewOptions()
	if opts.NumGroups != 3 {
		t.Fatalf("NumGroups = %d, want 3", opts.NumGroups)
	}
	if len(opts.GroupSizes) != int(opts.NumGroups) {
		t.Fatalf("len(GroupSizes) = %d, want NumGroups %d", len(opts.GroupSizes), opts.NumGroups)
	}
	if len(opts.GroupNames) != int(opts.NumGroups) {
		t.Fatalf("len(GroupNames) = %d, want NumGroups %d", len(opts.GroupNames), opts.NumGroups)
	}
	if len(opts.Tracks) != len(opts.TrackViews) {
		t.Fatalf("len(Tracks) = %d, len(TrackViews) = %d", len(opts.Tracks), len(opts.TrackViews))
	}
	if opts.TrackQRCodes == nil || opts.Tracks == nil || opts.TrackViews == nil ||
		opts.GroupNames == nil || opts.GroupSizes == nil || opts.IgnoreTracks == nil {
		t.Fatalf("NewOptions should initialize slices/maps: %+v", opts)
	}

	if !reflect.DeepEqual(opts.GroupSizes, []int64{30, 30, 30}) {
		t.Fatalf("GroupSizes = %#v, want [30 30 30]", opts.GroupSizes)
	}
	if !reflect.DeepEqual(opts.GroupNames, []string{"Group 1", "Group 2", "Group 3"}) {
		t.Fatalf("GroupNames = %#v, want default group names", opts.GroupNames)
	}
	if len(opts.Tracks) != 0 || len(opts.TrackViews) != 0 || len(opts.IgnoreTracks) != 0 {
		t.Fatalf("default track slices should be empty: tracks=%#v views=%#v ignored=%#v",
			opts.Tracks, opts.TrackViews, opts.IgnoreTracks)
	}
	if len(opts.TrackQRCodes) != 0 {
		t.Fatalf("TrackQRCodes = %#v, want empty map", opts.TrackQRCodes)
	}
	if opts.MinViews != 3 || opts.JudgingTimer != 300 || opts.MaxReqPerMin != 100 {
		t.Fatalf("numeric defaults = MinViews:%d JudgingTimer:%d MaxReqPerMin:%d, want 3/300/100",
			opts.MinViews, opts.JudgingTimer, opts.MaxReqPerMin)
	}
	if opts.SwitchingMode != "auto" || opts.AutoSwitchProp != 0.1 {
		t.Fatalf("switching defaults = %q/%v, want auto/0.1", opts.SwitchingMode, opts.AutoSwitchProp)
	}
	if opts.ClockSync || opts.Deliberation || opts.JudgeTracks || opts.MultiGroup || opts.BlockReqs {
		t.Fatalf("boolean defaults should be false: %+v", opts)
	}
	if opts.Clock != (ClockState{}) {
		t.Fatalf("Clock = %+v, want zero state", opts.Clock)
	}
}

// TestOptionsBSONUnmarshalKeepsDefaults checks that decoding into a
// struct pre-filled with defaults leaves omitted fields intact.
func TestOptionsBSONUnmarshalKeepsDefaults(t *testing.T) {
	raw, err := bson.Marshal(bson.M{
		"min_views":   int64(5),
		"tracks":      []string{"AI"},
		"track_views": []int64{2},
	})
	if err != nil {
		t.Fatalf("bson.Marshal error: %v", err)
	}

	opts := NewOptions()
	if err := bson.Unmarshal(raw, opts); err != nil {
		t.Fatalf("bson.Unmarshal error: %v", err)
	}

	if opts.MinViews != 5 {
		t.Fatalf("MinViews = %d, want 5", opts.MinViews)
	}
	if !reflect.DeepEqual(opts.Tracks, []string{"AI"}) || !reflect.DeepEqual(opts.TrackViews, []int64{2}) {
		t.Fatalf("present fields were not decoded: tracks=%#v views=%#v", opts.Tracks, opts.TrackViews)
	}
	wantGroups := []string{"Group 1", "Group 2", "Group 3"}
	if !reflect.DeepEqual(opts.GroupNames, wantGroups) {
		t.Fatalf("omitted GroupNames = %#v, want defaults %#v", opts.GroupNames, wantGroups)
	}
	if opts.IgnoreTracks == nil || len(opts.IgnoreTracks) != 0 {
		t.Fatalf("omitted IgnoreTracks = %#v, want non-nil empty slice", opts.IgnoreTracks)
	}
	wantSizes := []int64{30, 30, 30}
	if !reflect.DeepEqual(opts.GroupSizes, wantSizes) {
		t.Fatalf("omitted GroupSizes = %#v, want defaults %#v", opts.GroupSizes, wantSizes)
	}
	if opts.TrackQRCodes == nil {
		t.Fatal("omitted TrackQRCodes should remain a non-nil map default")
	}
}
