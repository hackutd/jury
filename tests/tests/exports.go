package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"tests/util"

	"go.mongodb.org/mongo-driver/bson"
)

// --- Export and judging extras tests ---

// ExportJudgesCsv verifies /admin/export/judges returns a CSV with the header
// row and the judges currently in the database.
func ExportJudgesCsv(context *util.Context) util.Result {
	if res := addJudgeOnly(context, "Export Judge", "export_judge@example.com"); !res.Success {
		return res
	}

	status, body := util.GetRequestWithStatus(context.Logger, "/admin/export/judges", util.AdminAuth())
	if status != 200 {
		return util.NewResult(false, fmt.Sprintf("GET /admin/export/judges returned %d: %s", status, body))
	}
	if !strings.Contains(body, "Name,Email,Notes,Code,Active,ReadWelcome,Seen,LastActivity") {
		return util.NewResult(false, "Judges export is missing the expected CSV header: "+body)
	}
	if !strings.Contains(body, "export_judge@example.com") {
		return util.NewResult(false, "Judges export is missing the created judge: "+body)
	}

	return util.ResultOk()
}

// ExportProjectsCsv verifies /admin/export/projects returns a CSV with the
// header row and the projects currently in the database.
func ExportProjectsCsv(context *util.Context) util.Result {
	if _, res := createTestProject(context, "Export Project One"); !res.Success {
		return res
	}

	status, body := util.GetRequestWithStatus(context.Logger, "/admin/export/projects", util.AdminAuth())
	if status != 200 {
		return util.NewResult(false, fmt.Sprintf("GET /admin/export/projects returned %d: %s", status, body))
	}
	if !strings.Contains(body, "Name,Table,Description,URL,TryLink,VideoLink,ChallengeList,Seen,Active,LastActivity") {
		return util.NewResult(false, "Projects export is missing the expected CSV header: "+body)
	}
	if !strings.Contains(body, "Export Project One") {
		return util.NewResult(false, "Projects export is missing the created project: "+body)
	}

	return util.ResultOk()
}

// ExportProjectsByChallengeZip verifies the challenge export produces a
// non-empty zip archive.
func ExportProjectsByChallengeZip(context *util.Context) util.Result {
	res := util.PostRequest(context.Logger, "/project/new", util.H{
		"name":           "Zip Challenge Project",
		"description":    "Project in a challenge",
		"url":            "https://example.com/zip",
		"try_link":       "",
		"video_link":     "",
		"challenge_list": "Zip Challenge",
	}, util.AdminAuth())
	if !util.IsOk(res) {
		return util.NewResult(false, "Failed to add challenge project: "+res)
	}

	status, body := util.GetRequestWithStatus(context.Logger, "/admin/export/challenges", util.AdminAuth())
	if status != 200 {
		return util.NewResult(false, fmt.Sprintf("GET /admin/export/challenges returned %d: %s", status, body))
	}
	if len(body) == 0 {
		return util.NewResult(false, "Challenge export should not be empty")
	}
	if !strings.HasPrefix(body, "PK") {
		return util.NewResult(false, "Challenge export should be a zip archive")
	}

	return util.ResultOk()
}

// ExportRankingsCsv verifies /admin/export/rankings includes judges that have
// submitted a ranking.
func ExportRankingsCsv(context *util.Context) util.Result {
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/reset", util.H{"type": "projects"}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to reset projects")
	}

	projectID, res := createTestProject(context, "Export Ranking Project")
	if !res.Success {
		return res
	}

	token, res := createNamedJudge(context, "export_ranking@example.com", "Export Ranking Judge")
	if !res.Success {
		return res
	}
	auth := util.JudgeAuth(token)

	nextRes := util.PostRequest(context.Logger, "/judge/next", nil, auth)
	if util.ExtractString(nextRes, "project_id") == "" {
		return util.NewResult(false, "GET /judge/next did not assign the ranking export project: "+nextRes)
	}
	if !util.IsOk(util.PostRequest(context.Logger, "/judge/finish", util.H{"notes": "", "starred": false}, auth)) {
		return util.NewResult(false, "Failed to finish the ranking export project")
	}
	rankRes := util.PostRequest(context.Logger, "/judge/rank", util.H{"ranking": []string{projectID}}, auth)
	if !util.IsOk(rankRes) {
		return util.NewResult(false, "Failed to submit ranking for export: "+rankRes)
	}

	status, body := util.GetRequestWithStatus(context.Logger, "/admin/export/rankings", util.AdminAuth())
	if status != 200 {
		return util.NewResult(false, fmt.Sprintf("GET /admin/export/rankings returned %d: %s", status, body))
	}
	if !strings.Contains(body, "Name,Code,Ranked,Unranked") {
		return util.NewResult(false, "Rankings export is missing the expected CSV header: "+body)
	}
	if !strings.Contains(body, "Export Ranking Judge") {
		return util.NewResult(false, "Rankings export is missing the judge with a ranking: "+body)
	}

	return util.ResultOk()
}

// JudgedProjectLookup verifies /judge/project/:id returns the judged copy of a
// seen project (with its URL) and rejects projects the judge never saw.
func JudgedProjectLookup(context *util.Context) util.Result {
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/reset", util.H{"type": "projects"}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to reset projects")
	}

	projectID, res := createTestProject(context, "Lookup Project")
	if !res.Success {
		return res
	}

	token, res := createNamedJudge(context, "lookup_judge@example.com", "Lookup Judge")
	if !res.Success {
		return res
	}
	auth := util.JudgeAuth(token)

	nextRes := util.PostRequest(context.Logger, "/judge/next", nil, auth)
	if assigned := util.ExtractString(nextRes, "project_id"); assigned != projectID {
		return util.NewResult(false, fmt.Sprintf("Expected /judge/next to assign %s, got '%s': %s", projectID, assigned, nextRes))
	}
	finishRes := util.PostRequest(context.Logger, "/judge/finish", util.H{"notes": "lookup notes", "starred": false}, auth)
	if !util.IsOk(finishRes) {
		return util.NewResult(false, "Failed to finish the lookup project: "+finishRes)
	}

	status, lookupRes := util.GetRequestWithStatus(context.Logger, "/judge/project/"+projectID, auth)
	if status != 200 {
		return util.NewResult(false, fmt.Sprintf("GET /judge/project/:id returned %d: %s", status, lookupRes))
	}

	var judged struct {
		ProjectID string `json:"project_id"`
		Name      string `json:"name"`
		Notes     string `json:"notes"`
		Url       string `json:"url"`
	}
	if err := json.Unmarshal([]byte(lookupRes), &judged); err != nil {
		return util.NewResult(false, "Could not parse /judge/project response: "+err.Error())
	}
	if judged.ProjectID != projectID {
		return util.NewResult(false, fmt.Sprintf("Judged project id should be %s, got '%s'", projectID, judged.ProjectID))
	}
	if judged.Name != "Lookup Project" {
		return util.NewResult(false, fmt.Sprintf("Judged project name should be 'Lookup Project', got '%s'", judged.Name))
	}
	if judged.Notes != "lookup notes" {
		return util.NewResult(false, fmt.Sprintf("Judged project notes should be 'lookup notes', got '%s'", judged.Notes))
	}
	if judged.Url != "https://example.com" {
		return util.NewResult(false, fmt.Sprintf("Judged project url should be 'https://example.com', got '%s'", judged.Url))
	}

	status, _ = util.GetRequestWithStatus(context.Logger, "/judge/project/000000000000000000000000", auth)
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("GET /judge/project/:id for an unseen project should return 400, got %d", status))
	}

	return util.ResultOk()
}

// ProjectCountReflectsProjects verifies /project/count matches the number of
// projects visible to a judge.
func ProjectCountReflectsProjects(context *util.Context) util.Result {
	token, res := createNamedJudge(context, "count_judge@example.com", "Count Judge")
	if !res.Success {
		return res
	}
	auth := util.JudgeAuth(token)

	before := util.ExtractInt(util.GetRequest(context.Logger, "/project/count", auth), "count")

	if _, res := createTestProject(context, "Count Project One"); !res.Success {
		return res
	}
	if _, res := createTestProject(context, "Count Project Two"); !res.Success {
		return res
	}

	after := util.ExtractInt(util.GetRequest(context.Logger, "/project/count", auth), "count")
	if after-before != 2 {
		return util.NewResult(false, fmt.Sprintf("Project count should increase by 2, went from %d to %d", before, after))
	}

	return util.ResultOk()
}

// ChallengesListExposesChallenge verifies the public /challenges endpoint
// returns challenges used by projects.
func ChallengesListExposesChallenge(context *util.Context) util.Result {
	res := util.PostRequest(context.Logger, "/project/new", util.H{
		"name":           "Challenge Project",
		"description":    "Project with a challenge",
		"url":            "https://example.com/challenge",
		"try_link":       "",
		"video_link":     "",
		"challenge_list": "Public Challenge",
	}, util.AdminAuth())
	if !util.IsOk(res) {
		return util.NewResult(false, "Failed to add challenge project: "+res)
	}

	status, challenges := util.GetRequestWithStatus(context.Logger, "/challenges", util.DefaultAuth())
	if status != 200 {
		return util.NewResult(false, fmt.Sprintf("GET /challenges returned %d: %s", status, challenges))
	}
	if !strings.Contains(challenges, "Public Challenge") {
		return util.NewResult(false, "Challenges list should include 'Public Challenge': "+challenges)
	}

	return util.ResultOk()
}

// RemoveFlagDeletesFlag verifies an admin can delete a flag created by a skip.
func RemoveFlagDeletesFlag(context *util.Context) util.Result {
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/reset", util.H{"type": "projects"}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to reset projects")
	}

	token, res := createNamedJudge(context, "flag_judge@example.com", "Flag Judge")
	if !res.Success {
		return res
	}
	auth := util.JudgeAuth(token)

	if _, res := createTestProject(context, "Flag Project"); !res.Success {
		return res
	}

	nextRes := util.PostRequest(context.Logger, "/judge/next", nil, auth)
	projectID := util.ExtractString(nextRes, "project_id")
	if projectID == "" {
		return util.NewResult(false, "GET /judge/next did not assign the flag project: "+nextRes)
	}
	if !util.IsOk(util.PostRequest(context.Logger, "/judge/skip", util.H{"reason": "absent"}, auth)) {
		return util.NewResult(false, "Failed to skip the flag project")
	}

	flagID, res := findFlagIDForProject(context, projectID)
	if !res.Success {
		return res
	}

	delRes := util.DeleteRequest(context.Logger, "/admin/flag/"+flagID, util.AdminAuth())
	if !util.IsOk(delRes) {
		return util.NewResult(false, "DELETE /admin/flag/:id failed: "+delRes)
	}

	flags := util.GetRequest(context.Logger, "/admin/flags", util.AdminAuth())
	var remaining []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(flags), &remaining); err != nil {
		return util.NewResult(false, "Could not parse /admin/flags response: "+err.Error())
	}
	for _, flag := range remaining {
		if flag.ID == flagID {
			return util.NewResult(false, "Deleted flag is still returned by /admin/flags")
		}
	}

	return util.ResultOk()
}

// ClockBackupPersistsState verifies /admin/clock/backup writes the in-memory
// clock state to the database.
func ClockBackupPersistsState(ctx *util.Context) util.Result {
	// Make sure the options document exists before backing up into it.
	util.GetRequest(ctx.Logger, "/admin/options", util.AdminAuth())

	if !util.IsOk(util.PostRequest(ctx.Logger, "/admin/clock/unpause", nil, util.AdminAuth())) {
		return util.NewResult(false, "Failed to unpause the clock")
	}
	if !util.IsOk(util.PostRequest(ctx.Logger, "/admin/clock/backup", nil, util.AdminAuth())) {
		return util.NewResult(false, "POST /admin/clock/backup failed")
	}

	running, res := readStoredClockRunning(ctx)
	if !res.Success {
		return res
	}
	if !running {
		return util.NewResult(false, "Clock backup should store the running clock as running")
	}

	// The stored state follows the in-memory clock, not the other way around.
	if !util.IsOk(util.PostRequest(ctx.Logger, "/admin/clock/pause", nil, util.AdminAuth())) {
		return util.NewResult(false, "Failed to pause the clock")
	}
	if !util.IsOk(util.PostRequest(ctx.Logger, "/admin/clock/backup", nil, util.AdminAuth())) {
		return util.NewResult(false, "POST /admin/clock/backup failed after pausing")
	}

	running, res = readStoredClockRunning(ctx)
	if !res.Success {
		return res
	}
	if running {
		return util.NewResult(false, "Clock backup should store the paused clock as paused")
	}

	// Leave the clock running for any judging tests that follow.
	if !util.IsOk(util.PostRequest(ctx.Logger, "/admin/clock/unpause", nil, util.AdminAuth())) {
		return util.NewResult(false, "Failed to unpause the clock after the backup test")
	}

	return util.ResultOk()
}

// CopelandScoresMatchRanking verifies the Copeland aggregation at both levels:
// the judge's own rankings_agg and the project scores exposed by /project/list.
func CopelandScoresMatchRanking(context *util.Context) util.Result {
	// Start from a clean database so no other judge contributes scores.
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/reset", util.H{"type": "all"}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to reset the database")
	}

	names := []string{"Copeland Alpha", "Copeland Beta", "Copeland Gamma"}
	ids := make(map[string]string, len(names))
	for _, name := range names {
		id, res := createTestProject(context, name)
		if !res.Success {
			return res
		}
		ids[name] = id
	}

	token, res := createNamedJudge(context, "copeland_judge@example.com", "Copeland Judge")
	if !res.Success {
		return res
	}
	auth := util.JudgeAuth(token)

	// See all three projects.
	for i := 0; i < len(names); i++ {
		nextRes := util.PostRequest(context.Logger, "/judge/next", nil, auth)
		if util.ExtractString(nextRes, "project_id") == "" {
			return util.NewResult(false, fmt.Sprintf("GET /judge/next did not assign project %d of %d: %s", i+1, len(names), nextRes))
		}
		finishRes := util.PostRequest(context.Logger, "/judge/finish", util.H{"notes": "", "starred": false}, auth)
		if !util.IsOk(finishRes) {
			return util.NewResult(false, "Failed to finish a Copeland project: "+finishRes)
		}
	}

	// Rank Alpha first and Gamma second; Beta stays unranked.
	rankRes := util.PostRequest(context.Logger, "/judge/rank", util.H{
		"ranking": []string{ids["Copeland Alpha"], ids["Copeland Gamma"]},
	}, auth)
	if !util.IsOk(rankRes) {
		return util.NewResult(false, "POST /judge/rank failed: "+rankRes)
	}

	// Copeland with rc=2 ranked and uc=1 unranked: c = rc + uc - 1 = 2,
	// so Alpha = 2, Gamma = 0, Beta = -2.
	expected := map[string]int64{
		ids["Copeland Alpha"]: 2,
		ids["Copeland Gamma"]: 0,
		ids["Copeland Beta"]:  -2,
	}

	judgeRes := util.GetRequest(context.Logger, "/judge", auth)
	var judge struct {
		RankingsAgg []struct {
			ProjectID string `json:"project_id"`
			Score     int64  `json:"score"`
		} `json:"rankings_agg"`
	}
	if err := json.Unmarshal([]byte(judgeRes), &judge); err != nil {
		return util.NewResult(false, "Could not parse /judge response: "+err.Error())
	}
	if len(judge.RankingsAgg) != 3 {
		return util.NewResult(false, fmt.Sprintf("Judge should have 3 aggregate rankings, got %d: %s", len(judge.RankingsAgg), judgeRes))
	}
	for _, agg := range judge.RankingsAgg {
		want, ok := expected[agg.ProjectID]
		if !ok {
			return util.NewResult(false, fmt.Sprintf("Unexpected project %s in rankings_agg", agg.ProjectID))
		}
		if agg.Score != want {
			return util.NewResult(false, fmt.Sprintf("rankings_agg score for %s should be %d, got %d", agg.ProjectID, want, agg.Score))
		}
	}

	// /project/list aggregates rankings_agg across judges.
	listRes := util.GetRequest(context.Logger, "/project/list", util.AdminAuth())
	var projects []struct {
		ID    string `json:"id"`
		Score int64  `json:"score"`
	}
	if err := json.Unmarshal([]byte(listRes), &projects); err != nil {
		return util.NewResult(false, "Could not parse /project/list response: "+err.Error())
	}
	if len(projects) != 3 {
		return util.NewResult(false, fmt.Sprintf("Expected 3 projects, got %d: %s", len(projects), listRes))
	}
	for _, project := range projects {
		want, ok := expected[project.ID]
		if !ok {
			return util.NewResult(false, fmt.Sprintf("Unexpected project %s in /project/list", project.ID))
		}
		if project.Score != want {
			return util.NewResult(false, fmt.Sprintf("Project score for %s should be %d, got %d", project.ID, want, project.Score))
		}
	}

	return util.ResultOk()
}

// --- Helpers ---

// findFlagIDForProject returns the ID of the flag recorded for a project.
func findFlagIDForProject(context *util.Context, projectID string) (string, util.Result) {
	flags := util.GetRequest(context.Logger, "/admin/flags", util.AdminAuth())
	var parsed []struct {
		ID        string  `json:"id"`
		ProjectID *string `json:"project_id"`
	}
	if err := json.Unmarshal([]byte(flags), &parsed); err != nil {
		return "", util.NewResult(false, "Could not parse /admin/flags response: "+err.Error())
	}
	for _, flag := range parsed {
		if flag.ProjectID != nil && *flag.ProjectID == projectID {
			return flag.ID, util.ResultOk()
		}
	}
	return "", util.NewResult(false, "Could not find a flag for project "+projectID+": "+flags)
}

// readStoredClockRunning reads the clock.running field from the options document.
func readStoredClockRunning(ctx *util.Context) (bool, util.Result) {
	var options struct {
		Clock struct {
			Running bool `bson:"running"`
		} `bson:"clock"`
	}
	err := ctx.Db.Collection("options").FindOne(context.Background(), bson.D{}).Decode(&options)
	if err != nil {
		return false, util.NewResult(false, "Could not read stored clock state: "+err.Error())
	}
	return options.Clock.Running, util.ResultOk()
}
