package funcs

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"strings"
	"testing"

	"server/models"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func parseCSVOutput(t *testing.T, data []byte) [][]string {
	t.Helper()
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		t.Fatalf("could not parse generated CSV: %v\n%s", err, data)
	}
	return rows
}

func TestParseJudgeCSVEmpty(t *testing.T) {
	judges, err := ParseJudgeCSV("", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if judges == nil || len(judges) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", judges)
	}
}

func TestParseJudgeCSVColumns(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		hasHeader bool
		wantName  string
		wantEmail string
		wantTrack string
		wantNotes string
	}{
		{
			name:      "two columns",
			content:   "Alice,alice@example.com\n",
			wantName:  "Alice",
			wantEmail: "alice@example.com",
		},
		{
			name:      "three columns add track",
			content:   "Bob,bob@example.com,Web\n",
			wantName:  "Bob",
			wantEmail: "bob@example.com",
			wantTrack: "Web",
		},
		{
			name:      "four columns add notes",
			content:   "Carol,carol@example.com,AI,first choice\n",
			wantName:  "Carol",
			wantEmail: "carol@example.com",
			wantTrack: "AI",
			wantNotes: "first choice",
		},
		{
			name:      "header is skipped",
			content:   "Name,Email,Track,Notes\nDave,dave@example.com,AI,notes\n",
			hasHeader: true,
			wantName:  "Dave",
			wantEmail: "dave@example.com",
			wantTrack: "AI",
			wantNotes: "notes",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			judges, err := ParseJudgeCSV(tt.content, tt.hasHeader)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(judges) != 1 {
				t.Fatalf("got %d judges, want 1", len(judges))
			}
			j := judges[0]
			if j.Name != tt.wantName || j.Email != tt.wantEmail ||
				j.Track != tt.wantTrack || j.Notes != tt.wantNotes {
				t.Fatalf("parsed judge = %+v, want name=%q email=%q track=%q notes=%q",
					j, tt.wantName, tt.wantEmail, tt.wantTrack, tt.wantNotes)
			}
			if j.Group != -1 {
				t.Fatalf("Group = %d, want -1", j.Group)
			}
		})
	}
}

func TestParseJudgeCSVOneColumnError(t *testing.T) {
	judges, err := ParseJudgeCSV("onlyname\n", false)
	if err == nil {
		t.Fatalf("expected error, got judges=%#v", judges)
	}
	if !strings.Contains(err.Error(), "onlyname") {
		t.Fatalf("error should name the bad record, got %q", err.Error())
	}
}

func TestParseJudgeCSVQuotedFields(t *testing.T) {
	content := "\"Doe, Jane\",jane@example.com,\"Track, One\",\"line one\nline two\"\n"
	judges, err := ParseJudgeCSV(content, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(judges) != 1 {
		t.Fatalf("got %d judges, want 1", len(judges))
	}
	j := judges[0]
	if j.Name != "Doe, Jane" || j.Email != "jane@example.com" ||
		j.Track != "Track, One" || j.Notes != "line one\nline two" {
		t.Fatalf("quoted fields parsed incorrectly: %+v", j)
	}
	if j.Group != -1 {
		t.Fatalf("Group = %d, want -1", j.Group)
	}
}

func TestCreateJudgeCSV(t *testing.T) {
	judges := []*models.Judge{
		{
			Name:         "Alice",
			Email:        "alice@example.com",
			Notes:        "note one",
			Code:         "12345678",
			Active:       true,
			ReadWelcome:  false,
			Seen:         12,
			LastActivity: primitive.DateTime(1700000000000),
		},
		{
			Name:         "Bob",
			Email:        "bob@example.com",
			Notes:        "",
			Code:         "87654321",
			Active:       false,
			ReadWelcome:  true,
			Seen:         0,
			LastActivity: primitive.DateTime(0),
		},
	}

	rows := parseCSVOutput(t, CreateJudgeCSV(judges))
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(rows))
	}
	if got := strings.Join(rows[0], ","); got != "Name,Email,Notes,Code,Active,ReadWelcome,Seen,LastActivity" {
		t.Fatalf("unexpected header: %q", got)
	}
	want1 := []string{"Alice", "alice@example.com", "note one", "12345678", "true", "false", "12", "1700000000000"}
	for i, w := range want1 {
		if rows[1][i] != w {
			t.Fatalf("row1[%d] = %q, want %q", i, rows[1][i], w)
		}
	}
	want2 := []string{"Bob", "bob@example.com", "", "87654321", "false", "true", "0", "0"}
	for i, w := range want2 {
		if rows[2][i] != w {
			t.Fatalf("row2[%d] = %q, want %q", i, rows[2][i], w)
		}
	}
}

func TestCreateProjectCSV(t *testing.T) {
	projects := []*models.Project{
		{
			Name:          "Project One",
			Location:      5,
			Description:   "desc",
			Url:           "http://example.com",
			TryLink:       "http://try.example.com",
			VideoLink:     "http://video.example.com",
			ChallengeList: []string{"AI", "Web"},
			Seen:          7,
			Active:        true,
			LastActivity:  primitive.DateTime(1700000000000),
		},
	}

	rows := parseCSVOutput(t, CreateProjectCSV(projects))
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	if got := strings.Join(rows[0], ","); got != "Name,Table,Description,URL,TryLink,VideoLink,ChallengeList,Seen,Active,LastActivity" {
		t.Fatalf("unexpected header: %q", got)
	}
	want := []string{
		"Project One", "Table 5", "desc", "http://example.com",
		"http://try.example.com", "http://video.example.com",
		"AI,Web", "7", "true", "1700000000000",
	}
	for i, w := range want {
		if rows[1][i] != w {
			t.Fatalf("row[%d] = %q, want %q", i, rows[1][i], w)
		}
	}
}

func TestCreateJudgeRankingCSV(t *testing.T) {
	p1 := &models.Project{Id: primitive.NewObjectID()}
	p2 := &models.Project{Id: primitive.NewObjectID()}
	p3 := &models.Project{Id: primitive.NewObjectID()}

	seen := []models.JudgedProject{
		{ProjectId: p1.Id, Location: 3},
		{ProjectId: p2.Id, Location: 1},
		{ProjectId: p3.Id, Location: 2},
	}

	judges := []*models.Judge{
		{
			Name:         "Ranker",
			Code:         "12345678",
			SeenProjects: seen,
			Rankings:     []primitive.ObjectID{p3.Id, p1.Id},
		},
		{
			Name:         "No Rankings",
			Code:         "11111111",
			SeenProjects: seen,
			Rankings:     []primitive.ObjectID{},
		},
		{
			Name:         "Overshoot",
			Code:         "87654321",
			SeenProjects: []models.JudgedProject{{ProjectId: p1.Id, Location: 3}},
			Rankings:     []primitive.ObjectID{p1.Id, primitive.NewObjectID()},
		},
	}

	rows := parseCSVOutput(t, CreateJudgeRankingCSV(judges))
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want header + Ranker + Overshoot", len(rows))
	}
	if got := strings.Join(rows[0], ","); got != "Name,Code,Ranked,Unranked" {
		t.Fatalf("unexpected header: %q", got)
	}
	wantRanker := []string{"Ranker", "12345678", "2,3", "1"}
	for i, w := range wantRanker {
		if rows[1][i] != w {
			t.Fatalf("Ranker row[%d] = %q, want %q", i, rows[1][i], w)
		}
	}
	wantOvershoot := []string{"Overshoot", "87654321", "3", ""}
	for i, w := range wantOvershoot {
		if rows[2][i] != w {
			t.Fatalf("Overshoot row[%d] = %q, want %q", i, rows[2][i], w)
		}
	}
}

func TestCreateProjectChallengeZip(t *testing.T) {
	projects := []*models.Project{
		{Name: "One", Location: 1, ChallengeList: []string{"AI"}},
		{Name: "Two", Location: 2, ChallengeList: []string{"AI", "Web"}},
		{Name: "Three", Location: 3, ChallengeList: []string{"Web"}},
		{Name: "None", Location: 4, ChallengeList: []string{}},
	}

	data, err := CreateProjectChallengeZip(projects)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	if len(zr.File) != 2 {
		t.Fatalf("got %d zip entries, want 2", len(zr.File))
	}

	gotNames := make(map[string][]string)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		rows := parseCSVOutput(t, content)
		for _, row := range rows[1:] {
			gotNames[f.Name] = append(gotNames[f.Name], row[0])
		}
	}

	check := func(name string, want []string) {
		got := gotNames[name]
		if len(got) != len(want) {
			t.Fatalf("%s has projects %v, want %v", name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s project[%d] = %q, want %q", name, i, got[i], want[i])
			}
		}
	}
	check("AI.csv", []string{"One", "Two"})
	check("Web.csv", []string{"Two", "Three"})
}

func TestCreateProjectChallengeZipEmpty(t *testing.T) {
	data, err := CreateProjectChallengeZip(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("expected a valid empty zip: %v", err)
	}
	if len(zr.File) != 0 {
		t.Fatalf("got %d entries, want 0", len(zr.File))
	}
}
