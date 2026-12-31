package models

import (
	"encoding/json"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestNewFlagValidReasons(t *testing.T) {
	reasons := []string{"busy", "absent", "cannot-demo", "too-complex", "offensive", "hidden-absent"}
	for _, reason := range reasons {
		t.Run(reason, func(t *testing.T) {
			project := NewProject("Project Name", 7, 1, "desc", "", "", "", nil)
			project.Id = primitive.NewObjectID()
			judge := &Judge{Id: primitive.NewObjectID(), Name: "Judge Name"}

			flag, err := NewFlag(project, judge, reason)
			if err != nil {
				t.Fatalf("NewFlag returned error: %v", err)
			}
			if flag == nil {
				t.Fatal("NewFlag returned nil flag")
			}
			if flag.Reason != reason {
				t.Fatalf("Reason = %q, want %q", flag.Reason, reason)
			}
			if flag.ProjectName != project.Name {
				t.Fatalf("ProjectName = %q, want %q", flag.ProjectName, project.Name)
			}
			if flag.ProjectLocation != project.Location {
				t.Fatalf("ProjectLocation = %d, want %d", flag.ProjectLocation, project.Location)
			}
			if flag.JudgeName != judge.Name {
				t.Fatalf("JudgeName = %q, want %q", flag.JudgeName, judge.Name)
			}
			if flag.ProjectId == nil || *flag.ProjectId != project.Id {
				t.Fatalf("ProjectId = %v, want %s", flag.ProjectId, project.Id.Hex())
			}
			if flag.JudgeId == nil || *flag.JudgeId != judge.Id {
				t.Fatalf("JudgeId = %v, want %s", flag.JudgeId, judge.Id.Hex())
			}
			if flag.Time <= 0 {
				t.Fatalf("Time should be set, got %d", flag.Time)
			}
		})
	}
}

func TestNewFlagInvalidReasons(t *testing.T) {
	project := NewProject("Project Name", 7, 1, "desc", "", "", "", nil)
	project.Id = primitive.NewObjectID()
	judge := &Judge{Id: primitive.NewObjectID(), Name: "Judge Name"}

	for _, reason := range []string{"", "Busy", "foo"} {
		flag, err := NewFlag(project, judge, reason)
		if err == nil {
			t.Errorf("NewFlag(reason=%q) expected error, got nil", reason)
		}
		if flag != nil {
			t.Errorf("NewFlag(reason=%q) expected nil flag, got %#v", reason, flag)
		}
	}
}

func TestFlagJSONRoundTrip(t *testing.T) {
	projectID := primitive.NewObjectID()
	judgeID := primitive.NewObjectID()
	flag := &Flag{
		Id:              primitive.NewObjectID(),
		ProjectId:       &projectID,
		JudgeId:         &judgeID,
		Time:            primitive.DateTime(1712345678901),
		ProjectName:     "Project",
		ProjectLocation: 12,
		JudgeName:       "Judge",
		Reason:          "busy",
	}

	raw, err := json.Marshal(flag)
	if err != nil {
		t.Fatalf("json.Marshal error: %v", err)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatalf("json.Unmarshal to map error: %v", err)
	}
	if got := string(object["time"]); got != "1712345678901" {
		t.Fatalf("time should marshal as an integer, got %s", got)
	}

	var got Flag
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}
	if got.Time != flag.Time {
		t.Fatalf("round-tripped Time = %d, want %d", got.Time, flag.Time)
	}
	if got.ProjectId == nil || *got.ProjectId != projectID {
		t.Fatal("round-tripped ProjectId mismatch")
	}
	if got.JudgeId == nil || *got.JudgeId != judgeID {
		t.Fatal("round-tripped JudgeId mismatch")
	}
	if got.ProjectName != flag.ProjectName || got.ProjectLocation != flag.ProjectLocation ||
		got.JudgeName != flag.JudgeName || got.Reason != flag.Reason {
		t.Fatalf("round-tripped flag mismatch: %+v", got)
	}
}
