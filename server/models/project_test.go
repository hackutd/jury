package models

import (
	"encoding/json"
	"sort"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestNewProjectAndDefaultProject(t *testing.T) {
	p := NewProject("Name", 5, 2, "desc", "http://url", "http://try", "http://video", []string{"AI"})
	if p.Name != "Name" || p.Location != 5 || p.Group != 2 || p.Description != "desc" ||
		p.Url != "http://url" || p.TryLink != "http://try" || p.VideoLink != "http://video" {
		t.Fatalf("NewProject did not copy fields: %+v", p)
	}
	if len(p.ChallengeList) != 1 || p.ChallengeList[0] != "AI" {
		t.Fatalf("ChallengeList = %#v", p.ChallengeList)
	}
	if !p.Active || p.Prioritized {
		t.Fatalf("Active/Prioritized = %v/%v, want true/false", p.Active, p.Prioritized)
	}
	if p.TrackSeen == nil || len(p.TrackSeen) != 0 {
		t.Fatalf("TrackSeen should be non-nil empty map, got %#v", p.TrackSeen)
	}
	if p.TrackStars == nil || len(p.TrackStars) != 0 {
		t.Fatalf("TrackStars should be non-nil empty map, got %#v", p.TrackStars)
	}

	d := DefaultProject()
	if d.Name != "" || d.Location != 0 || d.Group != 0 {
		t.Fatalf("DefaultProject fields = %+v", d)
	}
	if !d.Active {
		t.Fatal("DefaultProject should be active")
	}
	if d.ChallengeList == nil || len(d.ChallengeList) != 0 {
		t.Fatalf("DefaultProject ChallengeList should be non-nil empty, got %#v", d.ChallengeList)
	}
	if d.TrackSeen == nil || d.TrackStars == nil {
		t.Fatal("DefaultProject maps should be non-nil")
	}
}

func TestProjectJSONRoundTrip(t *testing.T) {
	p := NewProject("Project", 4, 1, "desc", "http://url", "http://try", "http://video", []string{"AI", "Web"})
	p.Id = primitive.NewObjectID()
	p.TrackSeen["AI"] = 2
	p.TrackStars["Web"] = 1
	p.LastActivity = primitive.DateTime(1712345678901)

	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("json.Marshal error: %v", err)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatalf("json.Unmarshal to map error: %v", err)
	}
	if got := string(object["last_activity"]); got != "1712345678901" {
		t.Fatalf("last_activity should marshal as an integer, got %s", got)
	}

	var got Project
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}
	if got.Id != p.Id || got.Name != p.Name || got.Location != p.Location ||
		got.Group != p.Group || got.Description != p.Description || got.Url != p.Url ||
		got.TryLink != p.TryLink || got.VideoLink != p.VideoLink || got.Active != p.Active ||
		got.LastActivity != p.LastActivity {
		t.Fatalf("round-tripped project mismatch: %+v", got)
	}
	if len(got.ChallengeList) != 2 || got.TrackSeen["AI"] != 2 || got.TrackStars["Web"] != 1 {
		t.Fatalf("round-tripped slices/maps mismatch: %+v", got)
	}
}

func TestSortByTableNumber(t *testing.T) {
	projects := []*Project{
		{Name: "nine", Location: 9},
		{Name: "two", Location: 2},
		{Name: "five", Location: 5},
	}
	sort.Sort(ByTableNumber(projects))
	want := []struct {
		name string
		loc  int64
	}{
		{name: "two", loc: 2},
		{name: "five", loc: 5},
		{name: "nine", loc: 9},
	}
	for i, w := range want {
		if projects[i].Name != w.name || projects[i].Location != w.loc {
			t.Fatalf("sorted[%d] = %s/%d, want %s/%d", i, projects[i].Name, projects[i].Location, w.name, w.loc)
		}
	}
}
