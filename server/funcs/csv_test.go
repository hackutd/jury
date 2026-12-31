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

func TestParseJudgeCSVMixedColumnsAndTrim(t *testing.T) {
	content := "Alice,alice@example.com\n  Bob  , bob@example.com , Web \nCarol,carol@example.com,AI, first choice \n"
	judges, err := ParseJudgeCSV(content, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(judges) != 3 {
		t.Fatalf("got %d judges, want 3", len(judges))
	}
	want := []struct {
		name, email, track, notes string
	}{
		{"Alice", "alice@example.com", "", ""},
		{"Bob", "bob@example.com", "Web", ""},
		{"Carol", "carol@example.com", "AI", "first choice"},
	}
	for i, w := range want {
		j := judges[i]
		if j.Name != w.name || j.Email != w.email || j.Track != w.track || j.Notes != w.notes {
			t.Fatalf("judge[%d] = %+v, want %+v", i, j, w)
		}
	}
}

func TestParseJudgeCSVStripsBOM(t *testing.T) {
	content := utf8BOM + "Name,Email\n" + "Alice,alice@example.com\n"
	judges, err := ParseJudgeCSV(content, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(judges) != 1 {
		t.Fatalf("got %d judges, want 1", len(judges))
	}
	if judges[0].Name != "Alice" || judges[0].Email != "alice@example.com" {
		t.Fatalf("parsed judge = %+v", judges[0])
	}
}

func TestParseJudgeCSVRequiredFields(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{"empty name", ",alice@example.com\n"},
		{"whitespace name", "   ,alice@example.com\n"},
		{"empty email", "Alice,\n"},
		{"whitespace email", "Alice,   \n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			judges, err := ParseJudgeCSV(tt.content, false)
			if err == nil {
				t.Fatalf("expected error, got judges=%#v", judges)
			}
			if judges != nil {
				t.Fatalf("expected nil judges on error, got %#v", judges)
			}
		})
	}
}

func TestParseJudgeCSVHeaderError(t *testing.T) {
	_, err := ParseJudgeCSV("bad\"header,email\nAlice,alice@example.com\n", true)
	if err == nil {
		t.Fatal("expected error for malformed header row")
	}
}

func encodeCSV(t *testing.T, rows [][]string) string {
	t.Helper()
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	for _, row := range rows {
		if err := w.Write(row); err != nil {
			t.Fatalf("writing CSV row: %v", err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		t.Fatalf("writing CSV: %v", err)
	}
	return buf.String()
}

func TestParseProjectCSVOptionalColumnsAndNumbering(t *testing.T) {
	options := models.NewOptions()
	options.GroupSizes = []int64{2, 10, 10}
	content := encodeCSV(t, [][]string{
		{"Name", "Description", "URL", "TryLink", "VideoLink", "Challenges"},
		{"  One  ", "  First desc  ", " https://example.com/one ", " https://example.com/try ", " https://example.com/video ", " AI , Web ,, "},
		{"Two", "Second", "https://example.com/two"},
		{"Three", "Third", "https://example.com/three", "", "", ""},
	})

	projects, err := ParseProjectCsv(content, true, 0, options)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 3 {
		t.Fatalf("got %d projects, want 3", len(projects))
	}

	one := projects[0]
	if one.Name != "One" || one.Description != "First desc" || one.Url != "https://example.com/one" {
		t.Fatalf("project one trimmed fields incorrect: %+v", one)
	}
	if one.TryLink != "https://example.com/try" || one.VideoLink != "https://example.com/video" {
		t.Fatalf("project one optional links incorrect: %+v", one)
	}
	if len(one.ChallengeList) != 2 || one.ChallengeList[0] != "AI" || one.ChallengeList[1] != "Web" {
		t.Fatalf("project one challenges = %#v, want [AI Web]", one.ChallengeList)
	}

	wantLocations := []int64{1, 2, 3}
	wantGroups := []int64{0, 1, 1}
	for i, project := range projects {
		if project.Location != wantLocations[i] {
			t.Fatalf("project[%d] Location = %d, want %d", i, project.Location, wantLocations[i])
		}
		if project.Group != wantGroups[i] {
			t.Fatalf("project[%d] Group = %d, want %d", i, project.Group, wantGroups[i])
		}
	}
	if projects[1].TryLink != "" || projects[1].VideoLink != "" || len(projects[1].ChallengeList) != 0 {
		t.Fatalf("project two optional fields should be empty: %+v", projects[1])
	}
}

func TestParseProjectCSVIgnoreTracksAndBOM(t *testing.T) {
	options := models.NewOptions()
	options.IgnoreTracks = []string{"Ignored"}
	content := utf8BOM + encodeCSV(t, [][]string{
		{"Keep One", "D", "https://example.com/1", "", "", "AI, Web"},
		{"Skip", "D", "https://example.com/skip", "", "", "Ignored"},
		{"Keep Two", "D", "https://example.com/2", "", "", "Web, Ignored"},
	})

	projects, err := ParseProjectCsv(content, false, 10, options)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 1 {
		t.Fatalf("got %d projects, want 1 (both rows with Ignored are skipped)", len(projects))
	}
	if projects[0].Name != "Keep One" || projects[0].Location != 11 {
		t.Fatalf("project = %+v, want Keep One at table 11", projects[0])
	}
}

func TestParseProjectCSVIgnoreSkipsWithoutConsumingTableNumber(t *testing.T) {
	options := models.NewOptions()
	options.IgnoreTracks = []string{"Ignored"}
	content := encodeCSV(t, [][]string{
		{"Keep One", "D", "https://example.com/1", "", "", "AI"},
		{"Skip", "D", "https://example.com/skip", "", "", "Ignored"},
		{"Keep Two", "D", "https://example.com/2", "", "", "Web"},
	})

	projects, err := ParseProjectCsv(content, false, 10, options)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 2 {
		t.Fatalf("got %d projects, want 2", len(projects))
	}
	if projects[0].Location != 11 || projects[1].Location != 12 {
		t.Fatalf("locations = %d, %d, want 11, 12", projects[0].Location, projects[1].Location)
	}
}

func TestParseProjectCSVErrors(t *testing.T) {
	options := models.NewOptions()
	tests := []struct {
		name       string
		content    string
		hasHeader  bool
		wantAnyErr bool
	}{
		{"too few columns", "OnlyName,OnlyDescription\n", false, true},
		{"empty name", ",Desc,https://example.com\n", false, true},
		{"whitespace name", "   ,Desc,https://example.com\n", false, true},
		{"empty description", "Name,,https://example.com\n", false, true},
		{"empty url", "Name,Desc,\n", false, true},
		{"invalid url", "Name,Desc,not-a-url\n", false, true},
		{"invalid try link", "Name,Desc,https://example.com,bad\n", false, true},
		{"invalid video link", "Name,Desc,https://example.com,,bad\n", false, true},
		{"malformed header", "bad\"header,desc,url\nName,Desc,https://example.com\n", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			projects, err := ParseProjectCsv(tt.content, tt.hasHeader, 0, options)
			if tt.wantAnyErr && err == nil {
				t.Fatalf("expected error, got projects=%#v", projects)
			}
			if err != nil && projects != nil {
				t.Fatalf("expected nil projects on error, got %#v", projects)
			}
		})
	}
}

func TestParseProjectCSVEmpty(t *testing.T) {
	projects, err := ParseProjectCsv("", false, 5, models.NewOptions())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if projects == nil || len(projects) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", projects)
	}
}

func devpostRow(title, url, status, description, tryLink, videoLink, challenges string) []string {
	return []string{title, url, status, "", "", "", description, tryLink, videoLink, challenges, "", "", "", ""}
}

func encodeDevpostCSV(t *testing.T, rows ...[]string) string {
	t.Helper()
	header := []string{"Project Title", "Submission Url", "Project Status", "Judging Status", "Highest Step Completed", "Project Created At", "About The Project", "Try it out Links", "Video Demo Link", "Opt-In Prizes", "Built With", "Notes", "Team Colleges", "Custom"}
	return encodeCSV(t, append([][]string{header}, rows...))
}

func TestParseDevpostCSV(t *testing.T) {
	options := models.NewOptions()
	options.GroupSizes = []int64{2, 10, 10}
	options.IgnoreTracks = []string{"Ignored"}
	content := utf8BOM + encodeDevpostCSV(t,
		devpostRow("  Dev One  ", " https://devpost.com/one ", "Submitted", " Desc one ", " https://devpost.com/try ", " https://devpost.com/video ", " Best Hack , AI "),
		devpostRow("Draft One", "https://devpost.com/draft", "Draft", "Draft desc", "", "", "AI"),
		devpostRow("Ignored One", "https://devpost.com/ignored", "Submitted", "Ignored desc", "", "", "Ignored"),
		devpostRow("Dev Two", "https://devpost.com/two", "Submitted", "Desc two", "", "", ""),
	)

	projects, err := ParseDevpostCSV(content, 5, options)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 2 {
		t.Fatalf("got %d projects, want 2 (draft and ignored skipped)", len(projects))
	}

	one := projects[0]
	if one.Name != "Dev One" || one.Url != "https://devpost.com/one" || one.Description != "Desc one" {
		t.Fatalf("devpost project trimmed fields incorrect: %+v", one)
	}
	if one.TryLink != "https://devpost.com/try" || one.VideoLink != "https://devpost.com/video" {
		t.Fatalf("devpost optional links incorrect: %+v", one)
	}
	if len(one.ChallengeList) != 2 || one.ChallengeList[0] != "Best Hack" || one.ChallengeList[1] != "AI" {
		t.Fatalf("devpost challenges = %#v", one.ChallengeList)
	}
	if one.Location != 6 || projects[1].Location != 7 {
		t.Fatalf("locations = %d, %d, want 6, 7", one.Location, projects[1].Location)
	}
	if one.Group != 1 || projects[1].Group != 1 {
		t.Fatalf("groups = %d, %d, want 1, 1", one.Group, projects[1].Group)
	}
	if len(projects[1].ChallengeList) != 0 {
		t.Fatalf("devpost empty challenges = %#v, want empty", projects[1].ChallengeList)
	}
}

func TestParseDevpostCSVErrors(t *testing.T) {
	options := models.NewOptions()
	tests := []struct {
		name    string
		content string
	}{
		{"too few columns", encodeDevpostCSV(t, []string{"a", "b", "c"})},
		{"empty title", encodeDevpostCSV(t, devpostRow("", "https://devpost.com/x", "Submitted", "D", "", "", ""))},
		{"empty url", encodeDevpostCSV(t, devpostRow("Title", "", "Submitted", "D", "", "", ""))},
		{"empty description", encodeDevpostCSV(t, devpostRow("Title", "https://devpost.com/x", "Submitted", "", "", "", ""))},
		{"invalid url", encodeDevpostCSV(t, devpostRow("Title", "not-a-url", "Submitted", "D", "", "", ""))},
		{"malformed header", "bad\"header\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			projects, err := ParseDevpostCSV(tt.content, 0, options)
			if err == nil {
				t.Fatalf("expected error, got projects=%#v", projects)
			}
		})
	}
}

func TestParseDevpostCSVEmpty(t *testing.T) {
	projects, err := ParseDevpostCSV("", 5, models.NewOptions())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if projects == nil || len(projects) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", projects)
	}
}

func TestDuplicateWarnings(t *testing.T) {
	existingProjects := []*models.Project{{Name: "Existing", Url: "https://example.com/existing"}}
	incomingProjects := []*models.Project{
		{Name: " existing ", Url: "https://example.com/new"},
		{Name: "Other", Url: "HTTPS://EXAMPLE.COM/EXISTING"},
	}
	projectWarnings := DuplicateProjectWarnings(existingProjects, incomingProjects)
	if len(projectWarnings) != 2 {
		t.Fatalf("got %d project warnings (%v), want 2", len(projectWarnings), projectWarnings)
	}

	existingJudges := []*models.Judge{{Name: "Alice", Email: "alice@example.com"}}
	incomingJudges := []*models.Judge{
		{Name: "alice", Email: "new@example.com"},
		{Name: "Bob", Email: "ALICE@example.com"},
	}
	judgeWarnings := DuplicateJudgeWarnings(existingJudges, incomingJudges)
	if len(judgeWarnings) != 2 {
		t.Fatalf("got %d judge warnings (%v), want 2", len(judgeWarnings), judgeWarnings)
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
