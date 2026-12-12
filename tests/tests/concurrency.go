package tests

import (
	"encoding/json"
	"fmt"
	"sync"
	"tests/util"
)

// --- Concurrency regression tests ---
//
// These cover the fixed bugs where two requests from the same judge raced:
// before the fixes, a WriteConflict surfaced as a 500 to the judge, a duplicate
// finish double-counted a project, or a duplicate skip created two flags.

// ConcurrentFinishRecordsOneSeenProject fires two /judge/finish requests at the
// same moment. Both must succeed (the loser is retried and becomes a no-op),
// and the judge must record the project exactly once.
func ConcurrentFinishRecordsOneSeenProject(context *util.Context) util.Result {
	projectID, auth, result := prepareSingleProject(context, "Concurrent Finish Project", "concurrent_finish@example.com", "Concurrent Finish Judge")
	if !result.Success {
		return result
	}

	statuses, bodies := postConcurrently(context, "/judge/finish", util.H{
		"notes":   "finished twice",
		"starred": false,
	}, auth, 2)

	for i := range statuses {
		if statuses[i] != 200 {
			return util.NewResult(false, fmt.Sprintf("concurrent /judge/finish request %d returned status %d: %s", i+1, statuses[i], bodies[i]))
		}
		if !isSingleJsonObject(bodies[i]) {
			return util.NewResult(false, fmt.Sprintf("concurrent /judge/finish request %d returned more than one JSON object: %q", i+1, bodies[i]))
		}
	}

	// The project must appear exactly once in the judge's seen projects.
	projectsRes := util.GetRequest(context.Logger, "/judge/projects", auth)
	occurrences := 0
	var seen []map[string]any
	if err := json.Unmarshal([]byte(projectsRes), &seen); err == nil {
		for _, project := range seen {
			if id, _ := project["project_id"].(string); id == projectID {
				occurrences++
			}
		}
	}
	if occurrences != 1 {
		return util.NewResult(false, fmt.Sprintf("project should be recorded exactly once after concurrent finishes, got %d entries: %s", occurrences, projectsRes))
	}

	judgeRes := util.GetRequest(context.Logger, "/judge", auth)
	if seenCount := util.ExtractInt(judgeRes, "seen"); seenCount != 1 {
		return util.NewResult(false, fmt.Sprintf("judge seen count should be 1 after concurrent finishes, got %d", seenCount))
	}

	return util.ResultOk()
}

// ConcurrentSkipCreatesOneFlag fires two /judge/skip requests at the same
// moment. The winner creates the flag; the loser finds no current project and
// is rejected cleanly. Neither may 500, and exactly one flag may be created.
func ConcurrentSkipCreatesOneFlag(context *util.Context) util.Result {
	_, auth, result := prepareSingleProject(context, "Concurrent Skip Project", "concurrent_skip@example.com", "Concurrent Skip Judge")
	if !result.Success {
		return result
	}

	flagsBefore := countFlags(util.GetRequest(context.Logger, "/admin/flags", util.AdminAuth()))

	statuses, bodies := postConcurrently(context, "/judge/skip", util.H{
		"reason": "absent",
	}, auth, 2)

	for i := range statuses {
		// The first request wins (200); the second sees current == nil (400).
		// A 500 or a missing response means the skip path is not race-safe.
		if statuses[i] != 200 && statuses[i] != 400 {
			return util.NewResult(false, fmt.Sprintf("concurrent /judge/skip request %d returned unexpected status %d: %s", i+1, statuses[i], bodies[i]))
		}
		if !isSingleJsonObject(bodies[i]) {
			return util.NewResult(false, fmt.Sprintf("concurrent /judge/skip request %d returned more than one JSON object: %q", i+1, bodies[i]))
		}
	}

	flagsAfter := countFlags(util.GetRequest(context.Logger, "/admin/flags", util.AdminAuth()))
	if flagsAfter-flagsBefore != 1 {
		return util.NewResult(false, fmt.Sprintf("concurrent skips should create exactly one flag, created %d", flagsAfter-flagsBefore))
	}

	return util.ResultOk()
}

// ConcurrentLoginsDoNotCrashServer fires a burst of logins for the same judge,
// like the start of judging. Before the limiter mutex fix, concurrent map
// writes were a fatal error that killed the whole server process.
func ConcurrentLoginsDoNotCrashServer(context *util.Context) util.Result {
	const logins = 50

	// Make sure the options document exists (groups reset the database first)
	// and lift the login rate limit so the burst is not rejected.
	util.GetRequest(context.Logger, "/admin/options", util.AdminAuth())
	maxRes := util.PostRequest(context.Logger, "/admin/max-reqs", util.H{
		"max_req_per_min": 10000,
	}, util.AdminAuth())
	if !util.IsOk(maxRes) {
		return util.NewResult(false, "Failed to raise the login rate limit: "+maxRes)
	}

	email := "concurrent_login@example.com"
	addRes := util.PostRequest(context.Logger, "/judge/new", util.H{
		"name":    "Concurrent Login Judge",
		"email":   email,
		"track":   "",
		"notes":   "",
		"no_send": true,
	}, util.AdminAuth())
	if !util.IsOk(addRes) {
		return util.NewResult(false, "Failed to add judge for concurrent logins: "+addRes)
	}

	code := extractJudgeCode(util.GetRequest(context.Logger, "/judge/list", util.AdminAuth()), email)
	if code == "" {
		return util.NewResult(false, "Could not find code for concurrent login judge")
	}

	statuses, bodies := postConcurrently(context, "/judge/login", util.H{"code": code}, util.DefaultAuth(), logins)

	validTokens := 0
	for i := range statuses {
		if statuses[i] == 0 {
			return util.NewResult(false, fmt.Sprintf("login request %d got no response; the server likely crashed under concurrent logins", i+1))
		}
		if statuses[i] != 200 {
			return util.NewResult(false, fmt.Sprintf("concurrent login request %d returned status %d: %s", i+1, statuses[i], bodies[i]))
		}
		if util.ExtractString(bodies[i], "token") != "" {
			validTokens++
		}
	}
	if validTokens != logins {
		return util.NewResult(false, fmt.Sprintf("all concurrent logins should return a token, got %d of %d", validTokens, logins))
	}

	// The server must still be healthy after the burst.
	if !util.IsOk(util.GetRequest(context.Logger, "/", util.DefaultAuth())) {
		return util.NewResult(false, "Backend is not healthy after a burst of concurrent logins")
	}

	return util.ResultOk()
}

// --- Helpers ---

// postConcurrently sends n identical POST requests at the same instant and
// returns their status codes and bodies, indexed by request order.
func postConcurrently(context *util.Context, url string, body util.H, auth string, n int) ([]int, []string) {
	statuses := make([]int, n)
	bodies := make([]string, n)

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			statuses[i], bodies[i] = util.PostRequestWithStatus(context.Logger, url, body, auth)
		}(i)
	}

	close(start)
	wg.Wait()

	return statuses, bodies
}

// prepareSingleProject resets the projects, adds one project, creates and logs
// in a judge, and assigns that project to them. It returns the assigned project
// id and the judge's auth header.
func prepareSingleProject(context *util.Context, projectName string, judgeEmail string, judgeName string) (string, string, util.Result) {
	resetRes := util.PostRequest(context.Logger, "/admin/reset", util.H{"type": "projects"}, util.AdminAuth())
	if !util.IsOk(resetRes) {
		return "", "", util.NewResult(false, "Failed to reset projects: "+resetRes)
	}

	addRes := util.PostRequest(context.Logger, "/project/new", util.H{
		"name":           projectName,
		"description":    "Concurrency regression test project",
		"url":            "https://example.com",
		"try_link":       "",
		"video_link":     "",
		"challenge_list": "",
	}, util.AdminAuth())
	if !util.IsOk(addRes) {
		return "", "", util.NewResult(false, "Failed to add project: "+addRes)
	}

	token, result := createNamedJudge(context, judgeEmail, judgeName)
	if !result.Success {
		return "", "", result
	}
	auth := util.JudgeAuth(token)

	nextRes := util.PostRequest(context.Logger, "/judge/next", nil, auth)
	assignedID := util.ExtractString(nextRes, "project_id")
	if assignedID == "" {
		return "", "", util.NewResult(false, "GET /judge/next did not assign a project: "+nextRes)
	}

	return assignedID, auth, util.ResultOk()
}

// isSingleJsonObject reports whether body is exactly one JSON object, which a
// double-written response body is not.
func isSingleJsonObject(body string) bool {
	var parsed map[string]any
	return json.Unmarshal([]byte(body), &parsed) == nil
}
