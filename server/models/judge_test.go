package models

import (
	"encoding/json"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// TestRandCodeFormat verifies judge codes keep the 8 digit numeric shape that
// the login page and emails expect.
func TestRandCodeFormat(t *testing.T) {
	const calls = 1000
	for i := range calls {
		code, err := RandCode()
		if err != nil {
			t.Fatalf("call %d: RandCode returned an error: %s", i, err)
		}

		if len(code) != 8 {
			t.Fatalf("call %d: RandCode should return 8 digits, got %q", i, code)
		}
		for _, c := range code {
			if c < '0' || c > '9' {
				t.Fatalf("call %d: RandCode should return digits only, got %q", i, code)
			}
		}
		if code[0] == '0' {
			t.Fatalf("call %d: RandCode should not return a leading zero, got %q", i, code)
		}
	}
}

func TestNewJudgeDefaults(t *testing.T) {
	judge, err := NewJudge("Alice", "alice@example.com", "AI", "some notes", 2)
	if err != nil {
		t.Fatalf("NewJudge returned error: %v", err)
	}
	if !judge.Active {
		t.Fatal("new judge should be active")
	}
	if judge.LastLocation != -1 {
		t.Fatalf("LastLocation = %d, want -1", judge.LastLocation)
	}
	if judge.SeenProjects == nil || len(judge.SeenProjects) != 0 {
		t.Fatalf("SeenProjects should be a non-nil empty slice, got %#v", judge.SeenProjects)
	}
	if judge.Rankings == nil || len(judge.Rankings) != 0 {
		t.Fatalf("Rankings should be a non-nil empty slice, got %#v", judge.Rankings)
	}
	if judge.RankingsAgg == nil || len(judge.RankingsAgg) != 0 {
		t.Fatalf("RankingsAgg should be a non-nil empty slice, got %#v", judge.RankingsAgg)
	}
	if judge.Flagged == nil || len(judge.Flagged) != 0 {
		t.Fatalf("Flagged should be a non-nil empty slice, got %#v", judge.Flagged)
	}
	if judge.Name != "Alice" || judge.Email != "alice@example.com" || judge.Track != "AI" ||
		judge.Notes != "some notes" || judge.Group != 2 {
		t.Fatalf("fields not copied: %+v", judge)
	}
	if len(judge.Code) != 8 || judge.Code[0] == '0' {
		t.Fatalf("invalid judge code %q", judge.Code)
	}
}

func TestNewDummyJudge(t *testing.T) {
	judge := NewDummyJudge()
	if judge.Id != primitive.NilObjectID {
		t.Fatalf("dummy judge Id = %s, want nil ObjectID", judge.Id.Hex())
	}
	if judge.Name != "system" {
		t.Fatalf("dummy judge Name = %q, want system", judge.Name)
	}
}

func TestJudgeProjectFromProject(t *testing.T) {
	project := &Project{
		Id:          primitive.NewObjectID(),
		Name:        "Project",
		Location:    9,
		Description: "Description",
	}
	got := JudgeProjectFromProject(project, "notes", true)
	if got.ProjectId != project.Id || got.Name != project.Name ||
		got.Location != project.Location || got.Description != project.Description {
		t.Fatalf("project fields not copied: %+v", got)
	}
	if got.Notes != "notes" || !got.Starred {
		t.Fatalf("notes/starred not copied: %+v", got)
	}
}

func TestJudgeJSONRoundTrip(t *testing.T) {
	judge, err := NewJudge("Alice", "alice@example.com", "AI", "notes", 1)
	if err != nil {
		t.Fatalf("NewJudge returned error: %v", err)
	}
	judge.Id = primitive.NewObjectID()
	judge.LastActivity = primitive.DateTime(1712345678901)

	raw, err := json.Marshal(judge)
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

	var got Judge
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}
	if got.LastActivity != judge.LastActivity {
		t.Fatalf("LastActivity = %d, want %d", got.LastActivity, judge.LastActivity)
	}
	if got.Id != judge.Id || got.Name != judge.Name || got.Code != judge.Code ||
		got.Email != judge.Email || got.Track != judge.Track || got.Group != judge.Group {
		t.Fatalf("round-tripped judge mismatch: %+v", got)
	}
}
