package tests

import (
	"encoding/json"
	"fmt"
	"strings"
	"tests/util"
)

// --- CSV / Devpost import tests ---

// ProjectCsvImport covers /project/csv: the header row is skipped and name,
// description, URL, try/video links and challenges all land on the projects.
func ProjectCsvImport(context *util.Context) util.Result {
	csv := `Name,Description,URL,TryLink,VideoLink,Challenges
CSV Import One,First imported project,https://example.com/one,https://example.com/try,https://example.com/video,"AI, Web"
CSV Import Two,Second imported project,https://example.com/two,,,
`

	status, res := util.PostMultipartFile(context.Logger, "/project/csv", "csv", "projects.csv", []byte(csv), map[string]string{
		"hasHeader": "true",
	}, util.AdminAuth())
	if status != 200 || !util.IsOk(res) {
		return util.NewResult(false, fmt.Sprintf("POST /project/csv returned %d: %s", status, res))
	}

	listRes := util.GetRequest(context.Logger, "/project/list", util.AdminAuth())
	if countProjectsInList(listRes) != 2 {
		return util.NewResult(false, fmt.Sprintf("CSV import should add 2 projects, got %d: %s", countProjectsInList(listRes), listRes))
	}

	checks := map[string]string{
		"description": "First imported project",
		"url":         "https://example.com/one",
		"try_link":    "https://example.com/try",
		"video_link":  "https://example.com/video",
	}
	for field, expected := range checks {
		if actual := findProjectFieldByName(listRes, "CSV Import One", field); actual != expected {
			return util.NewResult(false, fmt.Sprintf("Imported project %s should be '%s', got '%s'", field, expected, actual))
		}
	}

	challenges := findProjectFieldByName(listRes, "CSV Import One", "challenge_list")
	if !strings.Contains(challenges, "AI") || !strings.Contains(challenges, "Web") {
		return util.NewResult(false, fmt.Sprintf("Imported project should have AI and Web challenges, got '%s'", challenges))
	}

	// Table numbers are assigned sequentially starting after the highest existing table.
	if location := findProjectFieldByName(listRes, "CSV Import One", "location"); location != "1" {
		return util.NewResult(false, fmt.Sprintf("First imported project should be at table 1, got '%s'", location))
	}
	if location := findProjectFieldByName(listRes, "CSV Import Two", "location"); location != "2" {
		return util.NewResult(false, fmt.Sprintf("Second imported project should be at table 2, got '%s'", location))
	}

	return util.ResultOk()
}

// DevpostCsvImport covers /project/devpost: the header row is always skipped,
// draft submissions are ignored and the remaining columns are mapped.
func DevpostCsvImport(context *util.Context) util.Result {
	csv := `Project Title,Submission Url,Project Status,Judging Status,Highest Step Completed,Project Created At,About The Project,Try it out Links,Video Demo Link,Opt-In Prizes,Built With,Notes,Team Colleges,Custom
Devpost Submitted,https://devpost.com/submitted,Submitted,ignored,ignored,ignored,A devpost project,https://devpost.com/try,https://devpost.com/video,"Best Hack, AI",ignored,ignored,ignored,ignored
Devpost Draft,https://devpost.com/draft,Draft,ignored,ignored,ignored,Draft project,,,,ignored,ignored,ignored,ignored
`

	before := countProjectsInList(util.GetRequest(context.Logger, "/project/list", util.AdminAuth()))

	status, res := util.PostMultipartFile(context.Logger, "/project/devpost", "csv", "devpost.csv", []byte(csv), nil, util.AdminAuth())
	if status != 200 || !util.IsOk(res) {
		return util.NewResult(false, fmt.Sprintf("POST /project/devpost returned %d: %s", status, res))
	}

	listRes := util.GetRequest(context.Logger, "/project/list", util.AdminAuth())
	if after := countProjectsInList(listRes); after-before != 1 {
		return util.NewResult(false, fmt.Sprintf("Devpost import should add 1 project (drafts ignored), added %d", after-before))
	}

	if findProjectFieldByName(listRes, "Devpost Draft", "id") != "" {
		return util.NewResult(false, "Devpost draft submissions should not be imported")
	}

	checks := map[string]string{
		"description": "A devpost project",
		"url":         "https://devpost.com/submitted",
		"try_link":    "https://devpost.com/try",
		"video_link":  "https://devpost.com/video",
	}
	for field, expected := range checks {
		if actual := findProjectFieldByName(listRes, "Devpost Submitted", field); actual != expected {
			return util.NewResult(false, fmt.Sprintf("Imported Devpost project %s should be '%s', got '%s'", field, expected, actual))
		}
	}

	challenges := findProjectFieldByName(listRes, "Devpost Submitted", "challenge_list")
	if !strings.Contains(challenges, "Best Hack") || !strings.Contains(challenges, "AI") {
		return util.NewResult(false, fmt.Sprintf("Devpost project should have 'Best Hack' and 'AI' challenges, got '%s'", challenges))
	}

	return util.ResultOk()
}

// JudgeCsvImport covers /judge/csv: judge name, email, track and notes are
// imported without sending email.
func JudgeCsvImport(context *util.Context) util.Result {
	csv := `Name,Email,Track,Notes
CSV Judge One,csv_judge_one@example.com,,First judge note
CSV Judge Two,csv_judge_two@example.com,AI,Track judge note
`

	status, res := util.PostMultipartFile(context.Logger, "/judge/csv", "csv", "judges.csv", []byte(csv), map[string]string{
		"hasHeader": "true",
		"noSend":    "true",
	}, util.AdminAuth())
	if status != 200 || !util.IsOk(res) {
		return util.NewResult(false, fmt.Sprintf("POST /judge/csv returned %d: %s", status, res))
	}

	listRes := util.GetRequest(context.Logger, "/judge/list", util.AdminAuth())

	// Login codes must stay 8 digits and unique, otherwise a judge can log in
	// as somebody else (D9).
	var listedJudges []map[string]any
	if err := json.Unmarshal([]byte(listRes), &listedJudges); err != nil {
		return util.NewResult(false, "Could not parse judge list: "+err.Error())
	}
	codes := make(map[string]bool, len(listedJudges))
	for _, judge := range listedJudges {
		code, _ := judge["code"].(string)
		if len(code) != 8 {
			return util.NewResult(false, fmt.Sprintf("Judge code should be 8 digits, got %q", code))
		}
		for _, c := range code {
			if c < '0' || c > '9' {
				return util.NewResult(false, fmt.Sprintf("Judge code should be numeric, got %q", code))
			}
		}
		if codes[code] {
			return util.NewResult(false, "Two judges share the code "+code)
		}
		codes[code] = true
	}

	checks := []struct {
		email string
		name  string
		track string
		notes string
	}{
		{"csv_judge_one@example.com", "CSV Judge One", "", "First judge note"},
		{"csv_judge_two@example.com", "CSV Judge Two", "AI", "Track judge note"},
	}
	for _, check := range checks {
		if actual := findJudgeFieldByEmail(listRes, check.email, "name"); actual != check.name {
			return util.NewResult(false, fmt.Sprintf("Imported judge name should be '%s', got '%s'", check.name, actual))
		}
		if actual := findJudgeFieldByEmail(listRes, check.email, "track"); actual != check.track {
			return util.NewResult(false, fmt.Sprintf("Imported judge track should be '%s', got '%s'", check.track, actual))
		}
		if actual := findJudgeFieldByEmail(listRes, check.email, "notes"); actual != check.notes {
			return util.NewResult(false, fmt.Sprintf("Imported judge notes should be '%s', got '%s'", check.notes, actual))
		}
	}

	return util.ResultOk()
}

// MalformedProjectCsvRejected verifies a CSV row without the required
// name/description/url fields is rejected instead of inserting a partial project.
func MalformedProjectCsvRejected(context *util.Context) util.Result {
	before := countProjectsInList(util.GetRequest(context.Logger, "/project/list", util.AdminAuth()))

	status, res := util.PostMultipartFile(context.Logger, "/project/csv", "csv", "broken.csv", []byte("OnlyName,OnlyDescription\n"), map[string]string{
		"hasHeader": "false",
	}, util.AdminAuth())
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("Malformed project CSV should return 400, got %d: %s", status, res))
	}

	after := countProjectsInList(util.GetRequest(context.Logger, "/project/list", util.AdminAuth()))
	if after != before {
		return util.NewResult(false, fmt.Sprintf("Malformed project CSV must not add projects, count went from %d to %d", before, after))
	}

	return util.ResultOk()
}

// InvalidJudgeEmailCsvRejected verifies /judge/csv validates every email before
// writing anything, so one bad address rejects the whole batch.
func InvalidJudgeEmailCsvRejected(context *util.Context) util.Result {
	before := countJudgesInList(util.GetRequest(context.Logger, "/judge/list", util.AdminAuth()))

	csv := `Name,Email
Good Judge,good_csv_judge@example.com
Bad Judge,not-an-email
`
	status, res := util.PostMultipartFile(context.Logger, "/judge/csv", "csv", "judges.csv", []byte(csv), map[string]string{
		"hasHeader": "true",
		"noSend":    "true",
	}, util.AdminAuth())
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("Judge CSV with an invalid email should return 400, got %d: %s", status, res))
	}

	after := countJudgesInList(util.GetRequest(context.Logger, "/judge/list", util.AdminAuth()))
	if after != before {
		return util.NewResult(false, fmt.Sprintf("Judge CSV with an invalid email must not add judges, count went from %d to %d", before, after))
	}

	return util.ResultOk()
}

// --- Helpers ---

// countProjectsInList counts the projects in a /project/list response.
func countProjectsInList(body string) int {
	var projects []map[string]any
	if err := json.Unmarshal([]byte(body), &projects); err != nil {
		return 0
	}
	return len(projects)
}
