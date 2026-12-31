package judging

import (
	"testing"

	"server/models"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func flowTestProjects(locations ...int64) []*models.Project {
	projects := make([]*models.Project, 0, len(locations))
	for _, loc := range locations {
		projects = append(projects, &models.Project{
			Id:       primitive.NewObjectID(),
			Location: loc,
		})
	}
	return projects
}

func TestGetNextFreeProjectRandomWhenLastLocationIsMinusOne(t *testing.T) {
	projects := flowTestProjects(1, 5, 9)
	valid := map[int64]bool{1: true, 5: true, 9: true}
	seen := make(map[int64]bool, len(projects))
	for i := range 300 {
		got, err := GetNextFreeProject(-1, projects)
		if err != nil {
			t.Fatalf("call %d: unexpected error: %v", i, err)
		}
		if got == nil {
			t.Fatalf("call %d: got nil project", i)
		}
		if !valid[got.Location] {
			t.Fatalf("call %d: got project outside input set: %d", i, got.Location)
		}
		seen[got.Location] = true
	}
	if len(seen) != len(projects) {
		t.Fatalf("expected all %d projects to be picked over 300 calls, got %v", len(projects), seen)
	}
}

func TestGetNextFreeProjectNextAndWrap(t *testing.T) {
	tests := []struct {
		name      string
		current   int64
		locations []int64
		want      int64
	}{
		{name: "next table", current: 3, locations: []int64{5, 2, 9}, want: 5},
		{name: "strictly greater", current: 5, locations: []int64{5, 2, 9}, want: 9},
		{name: "at max wraps to lowest", current: 9, locations: []int64{5, 2, 9}, want: 2},
		{name: "past max wraps to lowest", current: 100, locations: []int64{5, 2, 9}, want: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			projects := flowTestProjects(tt.locations...)
			got, err := GetNextFreeProject(tt.current, projects)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got == nil || got.Location != tt.want {
				t.Fatalf("GetNextFreeProject(%d) = %v, want location %d", tt.current, got, tt.want)
			}
		})
	}
}

func TestGetNextFreeProjectSortsCallerSliceInPlace(t *testing.T) {
	projects := flowTestProjects(9, 5, 2)
	got, err := GetNextFreeProject(0, projects)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil || got.Location != 2 {
		t.Fatalf("expected location 2, got %v", got)
	}

	want := []int64{2, 5, 9}
	for i, wantLoc := range want {
		if projects[i].Location != wantLoc {
			t.Fatalf("projects were not sorted in place: at %d got %d, want %d", i, projects[i].Location, wantLoc)
		}
	}
}

func TestGetNextFreeProjectEmptyReturnsNil(t *testing.T) {
	tests := []struct {
		name     string
		current  int64
		projects []*models.Project
	}{
		{name: "random with nil slice", current: -1, projects: nil},
		{name: "next with empty slice", current: 0, projects: []*models.Project{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := GetNextFreeProject(tt.current, tt.projects)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != nil {
				t.Fatalf("expected nil project for empty input, got %v", got)
			}
		})
	}
}

// TestAbsentHideThreshold pins the B10 decision: a project is hidden on the
// third absence. The surrounding database logic needs Mongo, so only the
// threshold constant is covered here.
func TestAbsentHideThreshold(t *testing.T) {
	if absentHideThreshold != 3 {
		t.Fatalf("absentHideThreshold = %d, want 3", absentHideThreshold)
	}
}
