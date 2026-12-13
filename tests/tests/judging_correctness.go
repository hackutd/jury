package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"tests/util"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// --- Judging algorithm correctness regression tests (findings B1-B10) ---

// resetCorrectnessProjects clears projects and judging data so each test starts
// from a known state.
func resetCorrectnessProjects(ctx *util.Context) util.Result {
	res := util.PostRequest(ctx.Logger, "/admin/reset", util.H{"type": "projects"}, util.AdminAuth())
	return util.AssertOk(res, "Failed to reset projects: "+res)
}

// addCorrectnessProject creates a project and returns its ID.
func addCorrectnessProject(ctx *util.Context, name string, challengeList string) (string, util.Result) {
	res := util.PostRequest(ctx.Logger, "/project/new", util.H{
		"name":           name,
		"description":    "Judging correctness regression test",
		"url":            "https://example.com",
		"try_link":       "",
		"video_link":     "",
		"challenge_list": challengeList,
	}, util.AdminAuth())
	if !util.IsOk(res) {
		return "", util.NewResult(false, "Failed to add project '"+name+"': "+res)
	}
	return findProjectIDByName(ctx, name)
}

// nextCorrectnessProject assigns a project to the judge and returns its ID.
func nextCorrectnessProject(ctx *util.Context, auth string) (string, util.Result) {
	res := util.PostRequest(ctx.Logger, "/judge/next", nil, auth)
	id := util.ExtractString(res, "project_id")
	if id == "" {
		return "", util.NewResult(false, "POST /judge/next did not assign a project: "+res)
	}
	return id, util.ResultOk()
}

// finishCorrectnessProject finishes the judge's current project.
func finishCorrectnessProject(ctx *util.Context, auth string) util.Result {
	res := util.PostRequest(ctx.Logger, "/judge/finish", util.H{"notes": "", "starred": false}, auth)
	return util.AssertOk(res, "POST /judge/finish failed: "+res)
}

// createTrackJudge creates and logs in a judge assigned to a track.
func createTrackJudge(ctx *util.Context, email string, name string, track string) (string, util.Result) {
	addRes := util.PostRequest(ctx.Logger, "/judge/new", util.H{
		"name":    name,
		"email":   email,
		"track":   track,
		"notes":   "",
		"no_send": true,
	}, util.AdminAuth())
	if !util.IsOk(addRes) {
		return "", util.NewResult(false, "Failed to create track judge '"+name+"': "+addRes)
	}

	listRes := util.GetRequest(ctx.Logger, "/judge/list", util.AdminAuth())
	code := extractJudgeCode(listRes, email)
	if code == "" {
		return "", util.NewResult(false, "Could not find code for track judge: "+email)
	}

	loginRes := util.PostRequest(ctx.Logger, "/judge/login", util.H{"code": code}, util.DefaultAuth())
	token := util.ExtractString(loginRes, "token")
	if token == "" {
		return "", util.NewResult(false, "Judge login did not return a token for: "+email)
	}
	return token, util.ResultOk()
}

// projectActiveByName reports whether a project in a /project/list response is
// active, and whether the project was found at all.
func projectActiveByName(body string, name string) (bool, bool) {
	var projects []map[string]any
	if err := json.Unmarshal([]byte(body), &projects); err != nil {
		return false, false
	}
	for _, project := range projects {
		if project["name"] != name {
			continue
		}
		active, ok := project["active"].(bool)
		return active, ok
	}
	return false, false
}

// BusySkipDoesNotStarveJudge verifies that a judge who marks every remaining
// project busy still gets a project instead of an empty list (B6). Before the
// fix the busy flag filtered the only project out forever.
func BusySkipDoesNotStarveJudge(ctx *util.Context) util.Result {
	if res := resetCorrectnessProjects(ctx); !res.Success {
		return res
	}

	if _, res := addCorrectnessProject(ctx, "Busy Skip Project", ""); !res.Success {
		return res
	}

	token, result := createNamedJudge(ctx, "prg_busy@example.com", "PRG Busy Judge")
	if !result.Success {
		return result
	}
	auth := util.JudgeAuth(token)

	if _, res := nextCorrectnessProject(ctx, auth); !res.Success {
		return res
	}

	skipRes := util.PostRequest(ctx.Logger, "/judge/skip", util.H{"reason": "busy"}, auth)
	if !util.IsOk(skipRes) {
		return util.NewResult(false, "POST /judge/skip (busy) failed: "+skipRes)
	}

	status, body := util.PostRequestWithStatus(ctx.Logger, "/judge/next", nil, auth)
	if status != 200 {
		return util.NewResult(false, fmt.Sprintf("POST /judge/next after marking the only project busy returned %d: %s", status, body))
	}
	if util.ExtractString(body, "project_id") == "" {
		return util.NewResult(false, "Judge was left with no project after every project was marked busy: "+body)
	}

	return util.ResultOk()
}

// PrioritizedProjectOverridesMinViews verifies that an admin-prioritized
// project is picked even when another project has fewer views (B7). Before the
// fix the minimum-views narrowing removed the prioritized project first.
func PrioritizedProjectOverridesMinViews(ctx *util.Context) util.Result {
	if res := resetCorrectnessProjects(ctx); !res.Success {
		return res
	}

	lowViewID, res := addCorrectnessProject(ctx, "PRG Low View Project", "")
	if !res.Success {
		return res
	}
	prioritizedID, res := addCorrectnessProject(ctx, "PRG Prioritized Project", "")
	if !res.Success {
		return res
	}

	priRes := util.PutRequest(ctx.Logger, "/project/prioritize/"+prioritizedID, util.H{"prioritize": true}, util.AdminAuth())
	if !util.IsOk(priRes) {
		return util.NewResult(false, "PUT /project/prioritize/:id failed: "+priRes)
	}

	// A first judge sees the prioritized project, giving it more views than the
	// other project.
	tokenA, result := createNamedJudge(ctx, "prg_priority_a@example.com", "PRG Priority Judge A")
	if !result.Success {
		return result
	}
	authA := util.JudgeAuth(tokenA)
	assignedA, res := nextCorrectnessProject(ctx, authA)
	if !res.Success {
		return res
	}
	if assignedA != prioritizedID {
		return util.NewResult(false, fmt.Sprintf("prioritized project should be assigned first, got %s instead of %s", assignedA, prioritizedID))
	}
	if res := finishCorrectnessProject(ctx, authA); !res.Success {
		return res
	}

	// Picking a project clears its prioritized flag, so set it again.
	priRes = util.PutRequest(ctx.Logger, "/project/prioritize/"+prioritizedID, util.H{"prioritize": true}, util.AdminAuth())
	if !util.IsOk(priRes) {
		return util.NewResult(false, "PUT /project/prioritize/:id failed: "+priRes)
	}

	// A fresh judge must still get the prioritized project even though the
	// other project has fewer views.
	tokenB, result := createNamedJudge(ctx, "prg_priority_b@example.com", "PRG Priority Judge B")
	if !result.Success {
		return result
	}
	assignedB, res := nextCorrectnessProject(ctx, util.JudgeAuth(tokenB))
	if !res.Success {
		return res
	}
	if assignedB != prioritizedID {
		return util.NewResult(false, fmt.Sprintf("priority should override minimum views, got %s instead of %s (low-view project is %s)", assignedB, prioritizedID, lowViewID))
	}

	return util.ResultOk()
}

// RankRejectsInvalidProjects verifies that /judge/rank only accepts a
// duplicate-free subset of the judge's seen projects (B8).
func RankRejectsInvalidProjects(ctx *util.Context) util.Result {
	if res := resetCorrectnessProjects(ctx); !res.Success {
		return res
	}

	firstID, res := addCorrectnessProject(ctx, "PRG Rank First", "")
	if !res.Success {
		return res
	}
	secondID, res := addCorrectnessProject(ctx, "PRG Rank Second", "")
	if !res.Success {
		return res
	}

	token, result := createNamedJudge(ctx, "prg_rank@example.com", "PRG Rank Judge")
	if !result.Success {
		return result
	}
	auth := util.JudgeAuth(token)

	seenID, res := nextCorrectnessProject(ctx, auth)
	if !res.Success {
		return res
	}
	if res := finishCorrectnessProject(ctx, auth); !res.Success {
		return res
	}

	unseenID := firstID
	if seenID == firstID {
		unseenID = secondID
	}

	status, body := util.PostRequestWithStatus(ctx.Logger, "/judge/rank", util.H{
		"ranking": []string{seenID, seenID},
	}, auth)
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("ranking with duplicate projects should return 400, got %d: %s", status, body))
	}

	status, body = util.PostRequestWithStatus(ctx.Logger, "/judge/rank", util.H{
		"ranking": []string{unseenID},
	}, auth)
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("ranking with an unseen project should return 400, got %d: %s", status, body))
	}

	status, body = util.PostRequestWithStatus(ctx.Logger, "/judge/rank", util.H{
		"ranking": []string{seenID},
	}, auth)
	if status != 200 {
		return util.NewResult(false, fmt.Sprintf("ranking a seen project should return 200, got %d: %s", status, body))
	}

	return util.ResultOk()
}

// NotesUpdateTargetsOnlyThatProject verifies that updating notes does not
// rewrite the seen_projects array, rejects oversized notes, rejects unseen
// projects and respects deliberation mode (B9).
func NotesUpdateTargetsOnlyThatProject(ctx *util.Context) util.Result {
	if res := resetCorrectnessProjects(ctx); !res.Success {
		return res
	}

	if _, res := addCorrectnessProject(ctx, "PRG Notes One", ""); !res.Success {
		return res
	}
	if _, res := addCorrectnessProject(ctx, "PRG Notes Two", ""); !res.Success {
		return res
	}

	token, result := createNamedJudge(ctx, "prg_notes@example.com", "PRG Notes Judge")
	if !result.Success {
		return result
	}
	auth := util.JudgeAuth(token)

	firstSeen, res := nextCorrectnessProject(ctx, auth)
	if !res.Success {
		return res
	}
	if res := finishCorrectnessProject(ctx, auth); !res.Success {
		return res
	}
	secondSeen, res := nextCorrectnessProject(ctx, auth)
	if !res.Success {
		return res
	}
	if res := finishCorrectnessProject(ctx, auth); !res.Success {
		return res
	}

	notesRes := util.PutRequest(ctx.Logger, "/judge/notes/"+firstSeen, util.H{"notes": "first project note"}, auth)
	if !util.IsOk(notesRes) {
		return util.NewResult(false, "PUT /judge/notes/:id failed: "+notesRes)
	}

	projectsRes := util.GetRequest(ctx.Logger, "/judge/projects", auth)
	if notes := findSeenProjectField(projectsRes, firstSeen, "notes"); notes != "first project note" {
		return util.NewResult(false, fmt.Sprintf("notes for %s should be updated, got '%s'", firstSeen, notes))
	}
	if notes := findSeenProjectField(projectsRes, secondSeen, "notes"); notes != "" {
		return util.NewResult(false, fmt.Sprintf("notes for the other project should stay empty, got '%s'", notes))
	}

	unseenRes, res := addCorrectnessProject(ctx, "PRG Notes Unseen", "")
	if !res.Success {
		return res
	}
	status, body := util.PutRequestWithStatus(ctx.Logger, "/judge/notes/"+unseenRes, util.H{"notes": "should fail"}, auth)
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("notes for an unseen project should return 400, got %d: %s", status, body))
	}

	status, body = util.PutRequestWithStatus(ctx.Logger, "/judge/notes/"+firstSeen, util.H{"notes": strings.Repeat("a", 3000)}, auth)
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("oversized notes should return 400, got %d: %s", status, body))
	}

	// Deliberation blocks note changes like star and rank. Restore state before
	// asserting so a failed request cannot leave deliberation enabled.
	delibRes := util.PostRequest(ctx.Logger, "/admin/deliberation", util.H{"start": true}, util.AdminAuth())
	if !util.IsOk(delibRes) {
		return util.NewResult(false, "POST /admin/deliberation (start) failed: "+delibRes)
	}
	status, body = util.PutRequestWithStatus(ctx.Logger, "/judge/notes/"+firstSeen, util.H{"notes": "blocked"}, auth)
	stopRes := util.PostRequest(ctx.Logger, "/admin/deliberation", util.H{"start": false}, util.AdminAuth())
	unpauseRes := util.PostRequest(ctx.Logger, "/admin/clock/unpause", nil, util.AdminAuth())
	if !util.IsOk(stopRes) || !util.IsOk(unpauseRes) {
		return util.NewResult(false, "Failed to restore deliberation/clock state: "+stopRes+" "+unpauseRes)
	}
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("notes during deliberation should return 400, got %d: %s", status, body))
	}

	return util.ResultOk()
}

// ThirdAbsenceHidesProject verifies that a project is hidden on its third
// absence and that its absence counter is reset (B10).
func ThirdAbsenceHidesProject(ctx *util.Context) util.Result {
	if res := resetCorrectnessProjects(ctx); !res.Success {
		return res
	}

	projectID, res := addCorrectnessProject(ctx, "PRG Absent Project", "")
	if !res.Success {
		return res
	}

	for i := 1; i <= 3; i++ {
		token, result := createNamedJudge(ctx, fmt.Sprintf("prg_absent_%d@example.com", i), fmt.Sprintf("PRG Absent Judge %d", i))
		if !result.Success {
			return result
		}
		auth := util.JudgeAuth(token)

		assigned, res := nextCorrectnessProject(ctx, auth)
		if !res.Success {
			return res
		}
		if assigned != projectID {
			return util.NewResult(false, fmt.Sprintf("absence %d should be recorded for %s, got %s", i, projectID, assigned))
		}

		skipRes := util.PostRequest(ctx.Logger, "/judge/skip", util.H{"reason": "absent"}, auth)
		if !util.IsOk(skipRes) {
			return util.NewResult(false, fmt.Sprintf("POST /judge/skip (absent %d) failed: %s", i, skipRes))
		}

		listRes := util.GetRequest(ctx.Logger, "/project/list", util.AdminAuth())
		active, found := projectActiveByName(listRes, "PRG Absent Project")
		if !found {
			return util.NewResult(false, "Project disappeared from /project/list after an absence")
		}
		if i < 3 && !active {
			return util.NewResult(false, fmt.Sprintf("project should stay active after absence %d", i))
		}
		if i == 3 && active {
			return util.NewResult(false, "project should be hidden after its third absence")
		}
	}

	objectID, err := primitive.ObjectIDFromHex(projectID)
	if err != nil {
		return util.NewResult(false, "Invalid project ID returned by API: "+projectID)
	}
	var stored struct {
		AbsentCount int64 `bson:"absent_count"`
	}
	err = ctx.Db.Collection("projects").FindOne(context.Background(), bson.M{"_id": objectID}).Decode(&stored)
	if err != nil {
		return util.NewResult(false, "Could not read absent_count: "+err.Error())
	}
	if stored.AbsentCount != 0 {
		return util.NewResult(false, fmt.Sprintf("absent_count should reset after hiding, got %d", stored.AbsentCount))
	}

	return util.ResultOk()
}

// DeleteCurrentProjectRecoversJudge verifies that deleting the project a judge
// is currently viewing clears their current project so /judge/next can assign
// another one (B4).
func DeleteCurrentProjectRecoversJudge(ctx *util.Context) util.Result {
	if res := resetCorrectnessProjects(ctx); !res.Success {
		return res
	}

	firstID, res := addCorrectnessProject(ctx, "PRG Delete Current One", "")
	if !res.Success {
		return res
	}
	secondID, res := addCorrectnessProject(ctx, "PRG Delete Current Two", "")
	if !res.Success {
		return res
	}

	token, result := createNamedJudge(ctx, "prg_delete_current@example.com", "PRG Delete Current Judge")
	if !result.Success {
		return result
	}
	auth := util.JudgeAuth(token)

	assigned, res := nextCorrectnessProject(ctx, auth)
	if !res.Success {
		return res
	}

	delRes := util.DeleteRequest(ctx.Logger, "/project/"+assigned, util.AdminAuth())
	if !util.IsOk(delRes) {
		return util.NewResult(false, "DELETE /project/:id failed: "+delRes)
	}

	status, body := util.PostRequestWithStatus(ctx.Logger, "/judge/next", nil, auth)
	if status != 200 {
		return util.NewResult(false, fmt.Sprintf("POST /judge/next after deleting the current project returned %d: %s", status, body))
	}
	nextID := util.ExtractString(body, "project_id")
	if nextID == assigned {
		return util.NewResult(false, "Deleted project was assigned again")
	}
	remaining := firstID
	if assigned == firstID {
		remaining = secondID
	}
	if nextID != remaining {
		return util.NewResult(false, fmt.Sprintf("expected the remaining project %s, got '%s'", remaining, nextID))
	}

	if res := finishCorrectnessProject(ctx, auth); !res.Success {
		return res
	}

	return util.ResultOk()
}

// FinishDeletedProjectReturnsConflict verifies that finishing a project that
// was deleted out from under the judge returns a clean 409 instead of panicking
// (B4).
func FinishDeletedProjectReturnsConflict(ctx *util.Context) util.Result {
	if res := resetCorrectnessProjects(ctx); !res.Success {
		return res
	}

	projectID, res := addCorrectnessProject(ctx, "PRG Deleted Finish Project", "")
	if !res.Success {
		return res
	}

	token, result := createNamedJudge(ctx, "prg_deleted_finish@example.com", "PRG Deleted Finish Judge")
	if !result.Success {
		return result
	}
	auth := util.JudgeAuth(token)

	assigned, res := nextCorrectnessProject(ctx, auth)
	if !res.Success {
		return res
	}

	objectID, err := primitive.ObjectIDFromHex(projectID)
	if err != nil {
		return util.NewResult(false, "Invalid project ID returned by API: "+projectID)
	}
	if _, err := ctx.Db.Collection("projects").DeleteOne(context.Background(), bson.M{"_id": objectID}); err != nil {
		return util.NewResult(false, "Could not delete project directly: "+err.Error())
	}

	status, body := util.PostRequestWithStatus(ctx.Logger, "/judge/finish", util.H{"notes": "", "starred": false}, auth)
	if status != 409 {
		return util.NewResult(false, fmt.Sprintf("finishing a deleted project (assigned %s) should return 409, got %d: %s", assigned, status, body))
	}

	// The dangling current project must have been cleared, so a skip now fails
	// cleanly instead of dereferencing the deleted project.
	status, body = util.PostRequestWithStatus(ctx.Logger, "/judge/skip", util.H{"reason": "absent"}, auth)
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("skipping with no current project should return 400, got %d: %s", status, body))
	}

	return util.ResultOk()
}

// RemovedTrackDoesNotBreakJudgeNext verifies that removing a track while a
// track judge is active does not panic /judge/next (B3).
func RemovedTrackDoesNotBreakJudgeNext(ctx *util.Context) util.Result {
	if res := resetCorrectnessProjects(ctx); !res.Success {
		return res
	}

	if !util.IsOk(util.PostRequest(ctx.Logger, "/admin/tracks", util.H{"tracks": []string{"PRG Track"}}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to set PRG track")
	}
	if !util.IsOk(util.PostRequest(ctx.Logger, "/admin/options", util.H{"judge_tracks": true}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to enable track judging")
	}

	if _, res := addCorrectnessProject(ctx, "PRG Track Project", "PRG Track"); !res.Success {
		return res
	}

	token, result := createTrackJudge(ctx, "prg_track@example.com", "PRG Track Judge", "PRG Track")
	if !result.Success {
		return result
	}
	auth := util.JudgeAuth(token)

	// Remove the track the judge is assigned to, then ask for a project.
	removeRes := util.PostRequest(ctx.Logger, "/admin/tracks", util.H{"tracks": []string{}}, util.AdminAuth())
	status, body := util.PostRequestWithStatus(ctx.Logger, "/judge/next", nil, auth)
	restoreTracks := util.PostRequest(ctx.Logger, "/admin/options", util.H{"judge_tracks": false}, util.AdminAuth())

	if !util.IsOk(removeRes) {
		return util.NewResult(false, "Failed to remove PRG track: "+removeRes)
	}
	if !util.IsOk(restoreTracks) {
		return util.NewResult(false, "Failed to disable track judging: "+restoreTracks)
	}
	if status != 200 {
		return util.NewResult(false, fmt.Sprintf("POST /judge/next after removing the judge's track returned %d: %s", status, body))
	}

	return util.ResultOk()
}
