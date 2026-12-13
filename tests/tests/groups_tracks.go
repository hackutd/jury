package tests

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"tests/util"
)

// --- Admin group, track and settings tests ---
//
// These cover the settings endpoints that had no integration tests: number of
// groups, group sizes, max requests, tracks/track views, group info, and the
// judge/project group movement actions.

// adminOptionsResponse is the subset of /admin/options these tests inspect.
type adminOptionsResponse struct {
	NumGroups    int64    `json:"num_groups"`
	GroupSizes   []int64  `json:"group_sizes"`
	MultiGroup   bool     `json:"multi_group"`
	GroupNames   []string `json:"group_names"`
	Tracks       []string `json:"tracks"`
	TrackViews   []int64  `json:"track_views"`
	MaxReqPerMin int64    `json:"max_req_per_min"`
}

// SetNumGroupsUpdatesOptions verifies the group count can be changed and that
// the group-size list is resized with it, and that zero is rejected.
func SetNumGroupsUpdatesOptions(context *util.Context) util.Result {
	res := util.PostRequest(context.Logger, "/admin/num-groups", util.H{
		"num_groups": 2,
	}, util.AdminAuth())
	if !util.IsOk(res) {
		return util.NewResult(false, "POST /admin/num-groups failed: "+res)
	}

	options, raw := getAdminOptions(context)
	if options.NumGroups != 2 {
		return util.NewResult(false, fmt.Sprintf("num_groups should be 2, got %d: %s", options.NumGroups, raw))
	}
	if len(options.GroupSizes) != 2 {
		return util.NewResult(false, fmt.Sprintf("group_sizes should be resized to 2 entries, got %v", options.GroupSizes))
	}

	status, res := util.PostRequestWithStatus(context.Logger, "/admin/num-groups", util.H{
		"num_groups": 0,
	}, util.AdminAuth())
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("num_groups=0 should return 400, got %d: %s", status, res))
	}

	return util.ResultOk()
}

// SetGroupSizesUpdatesOptions verifies group sizes persist and an empty list is rejected.
func SetGroupSizesUpdatesOptions(context *util.Context) util.Result {
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/num-groups", util.H{"num_groups": 3}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to reset num_groups to 3")
	}

	res := util.PostRequest(context.Logger, "/admin/group-sizes", util.H{
		"group_sizes": []int64{4, 5, 6},
	}, util.AdminAuth())
	if !util.IsOk(res) {
		return util.NewResult(false, "POST /admin/group-sizes failed: "+res)
	}

	options, raw := getAdminOptions(context)
	if !slices.Equal(options.GroupSizes, []int64{4, 5, 6}) {
		return util.NewResult(false, fmt.Sprintf("group_sizes should be [4 5 6], got %v: %s", options.GroupSizes, raw))
	}

	status, res := util.PostRequestWithStatus(context.Logger, "/admin/group-sizes", util.H{
		"group_sizes": []int64{},
	}, util.AdminAuth())
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("empty group_sizes should return 400, got %d: %s", status, res))
	}

	return util.ResultOk()
}

// SetMaxReqsUpdatesOptions verifies the login rate limit is updated and that
// invalid values are rejected. The limiter is restored to its default.
func SetMaxReqsUpdatesOptions(context *util.Context) util.Result {
	res := util.PostRequest(context.Logger, "/admin/max-reqs", util.H{
		"max_req_per_min": 250,
	}, util.AdminAuth())
	if !util.IsOk(res) {
		return util.NewResult(false, "POST /admin/max-reqs failed: "+res)
	}

	options, raw := getAdminOptions(context)
	if options.MaxReqPerMin != 250 {
		return util.NewResult(false, fmt.Sprintf("max_req_per_min should be 250, got %d: %s", options.MaxReqPerMin, raw))
	}

	status, res := util.PostRequestWithStatus(context.Logger, "/admin/max-reqs", util.H{
		"max_req_per_min": 0,
	}, util.AdminAuth())
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("max_req_per_min=0 should return 400, got %d: %s", status, res))
	}

	// Restore the default so later groups' login counts behave normally.
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/max-reqs", util.H{"max_req_per_min": 100}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to restore default max_req_per_min")
	}

	return util.ResultOk()
}

// GroupInfoReflectsSettings verifies the public /group-info endpoint exposes
// the configured group names and the multi-group flag.
func GroupInfoReflectsSettings(context *util.Context) util.Result {
	res := util.PostRequest(context.Logger, "/admin/options", util.H{
		"multi_group": true,
		"group_names": []string{"Alpha", "Beta", "Gamma"},
	}, util.AdminAuth())
	if !util.IsOk(res) {
		return util.NewResult(false, "Failed to enable multi-group settings: "+res)
	}

	status, res := util.GetRequestWithStatus(context.Logger, "/group-info", util.DefaultAuth())
	if status != 200 {
		return util.NewResult(false, fmt.Sprintf("GET /group-info returned %d: %s", status, res))
	}

	var info struct {
		Names   []string `json:"names"`
		Enabled bool     `json:"enabled"`
	}
	if err := json.Unmarshal([]byte(res), &info); err != nil {
		return util.NewResult(false, "Could not parse /group-info response: "+err.Error())
	}
	if !info.Enabled {
		return util.NewResult(false, "group-info should report multi-group as enabled")
	}
	if !slices.Equal(info.Names, []string{"Alpha", "Beta", "Gamma"}) {
		return util.NewResult(false, fmt.Sprintf("group-info names should be Alpha/Beta/Gamma, got %v", info.Names))
	}

	// Restore the default so judging tests are not affected.
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/options", util.H{"multi_group": false}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to disable multi-group")
	}

	return util.ResultOk()
}

// SwapJudgeGroupsWraps verifies /admin/groups/swap increments every judge's
// group and wraps around at num_groups.
func SwapJudgeGroupsWraps(context *util.Context) util.Result {
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/num-groups", util.H{"num_groups": 3}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to set num_groups to 3")
	}

	emails := []string{"swap_judge_one@example.com", "swap_judge_two@example.com"}
	for i, email := range emails {
		if res := addJudgeOnly(context, fmt.Sprintf("Swap Judge %d", i+1), email); !res.Success {
			return res
		}
	}

	listRes := util.GetRequest(context.Logger, "/judge/list", util.AdminAuth())
	start, res := judgeGroups(listRes, emails)
	if !res.Success {
		return res
	}

	for step := 1; step <= 3; step++ {
		swapRes := util.PostRequest(context.Logger, "/admin/groups/swap", nil, util.AdminAuth())
		if !util.IsOk(swapRes) {
			return util.NewResult(false, "POST /admin/groups/swap failed: "+swapRes)
		}

		listRes = util.GetRequest(context.Logger, "/judge/list", util.AdminAuth())
		for i, email := range emails {
			expected := (start[i] + int64(step)) % 3
			actual := findJudgeFieldByEmail(listRes, email, "group")
			if actual != fmt.Sprintf("%d", expected) {
				return util.NewResult(false, fmt.Sprintf("After swap %d, judge %s should be in group %d, got '%s'", step, email, expected, actual))
			}
		}
	}

	return util.ResultOk()
}

// MoveJudgeToGroup verifies a single judge can be moved to another group.
func MoveJudgeToGroup(context *util.Context) util.Result {
	email := "move_judge@example.com"
	if res := addJudgeOnly(context, "Move Judge", email); !res.Success {
		return res
	}

	id, res := findJudgeIDByEmail(context, email)
	if !res.Success {
		return res
	}

	moveRes := util.PutRequest(context.Logger, "/judge/move/group/"+id, util.H{"group": 2}, util.AdminAuth())
	if !util.IsOk(moveRes) {
		return util.NewResult(false, "PUT /judge/move/group/:id failed: "+moveRes)
	}

	listRes := util.GetRequest(context.Logger, "/judge/list", util.AdminAuth())
	if group := findJudgeFieldByEmail(listRes, email, "group"); group != "2" {
		return util.NewResult(false, fmt.Sprintf("Judge should be in group 2, got '%s'", group))
	}

	return util.ResultOk()
}

// MoveSelectedJudgesToGroup verifies the bulk judge group move endpoint.
func MoveSelectedJudgesToGroup(context *util.Context) util.Result {
	emails := []string{"bulk_judge_one@example.com", "bulk_judge_two@example.com"}
	ids := make([]string, 0, len(emails))
	for i, email := range emails {
		if res := addJudgeOnly(context, fmt.Sprintf("Bulk Judge %d", i+1), email); !res.Success {
			return res
		}
		id, res := findJudgeIDByEmail(context, email)
		if !res.Success {
			return res
		}
		ids = append(ids, id)
	}

	moveRes := util.PostRequest(context.Logger, "/judge/move/group", util.H{
		"items": ids,
		"group": 1,
	}, util.AdminAuth())
	if !util.IsOk(moveRes) {
		return util.NewResult(false, "POST /judge/move/group failed: "+moveRes)
	}

	listRes := util.GetRequest(context.Logger, "/judge/list", util.AdminAuth())
	for _, email := range emails {
		if group := findJudgeFieldByEmail(listRes, email, "group"); group != "1" {
			return util.NewResult(false, fmt.Sprintf("Judge %s should be in group 1, got '%s'", email, group))
		}
	}

	return util.ResultOk()
}

// MoveProjectToGroup verifies a project can be moved to another group, gets a
// table number inside that group, and that an invalid group is rejected.
func MoveProjectToGroup(context *util.Context) util.Result {
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/num-groups", util.H{"num_groups": 3}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to set num_groups to 3")
	}

	id, res := createTestProject(context, "Group Move Project")
	if !res.Success {
		return res
	}

	moveRes := util.PutRequest(context.Logger, "/project/move/group/"+id, util.H{"group": 2}, util.AdminAuth())
	if !util.IsOk(moveRes) {
		return util.NewResult(false, "PUT /project/move/group/:id failed: "+moveRes)
	}

	listRes := util.GetRequest(context.Logger, "/project/list", util.AdminAuth())
	if group := findProjectFieldByName(listRes, "Group Move Project", "group"); group != "2" {
		return util.NewResult(false, fmt.Sprintf("Project should be in group 2, got '%s'", group))
	}
	if location := findProjectFieldByName(listRes, "Group Move Project", "location"); location != "1" {
		return util.NewResult(false, fmt.Sprintf("First project in an empty group should be at table 1, got '%s'", location))
	}

	status, body := util.PutRequestWithStatus(context.Logger, "/project/move/group/"+id, util.H{"group": 99}, util.AdminAuth())
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("Moving a project to an invalid group should return 400, got %d: %s", status, body))
	}

	return util.ResultOk()
}

// MoveSelectedProjectsToGroup verifies the bulk project group move endpoint.
func MoveSelectedProjectsToGroup(context *util.Context) util.Result {
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/num-groups", util.H{"num_groups": 3}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to set num_groups to 3")
	}

	names := []string{"Bulk Group Project One", "Bulk Group Project Two"}
	ids := make([]string, 0, len(names))
	for _, name := range names {
		id, res := createTestProject(context, name)
		if !res.Success {
			return res
		}
		ids = append(ids, id)
	}

	moveRes := util.PostRequest(context.Logger, "/project/move/group", util.H{
		"items": ids,
		"group": 2,
	}, util.AdminAuth())
	if !util.IsOk(moveRes) {
		return util.NewResult(false, "POST /project/move/group failed: "+moveRes)
	}

	listRes := util.GetRequest(context.Logger, "/project/list", util.AdminAuth())
	for _, name := range names {
		if group := findProjectFieldByName(listRes, name, "group"); group != "2" {
			return util.NewResult(false, fmt.Sprintf("Project %s should be in group 2, got '%s'", name, group))
		}
	}

	return util.ResultOk()
}

// ReassignProjectNumbers verifies /project/reassign closes table-number gaps.
func ReassignProjectNumbers(context *util.Context) util.Result {
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/reset", util.H{"type": "projects"}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to reset projects")
	}

	names := []string{"Reassign Project One", "Reassign Project Two", "Reassign Project Three"}
	ids := make([]string, 0, len(names))
	for _, name := range names {
		id, res := createTestProject(context, name)
		if !res.Success {
			return res
		}
		ids = append(ids, id)
	}

	// Leave a gap, then reassign.
	if !util.IsOk(util.PutRequest(context.Logger, "/project/move/"+ids[0], util.H{"location": 999}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to move project to table 999")
	}

	res := util.PostRequest(context.Logger, "/project/reassign", nil, util.AdminAuth())
	if !util.IsOk(res) {
		return util.NewResult(false, "POST /project/reassign failed: "+res)
	}

	listRes := util.GetRequest(context.Logger, "/project/list", util.AdminAuth())
	locations := make([]int64, 0, len(names))
	for _, name := range names {
		raw := findProjectFieldByName(listRes, name, "location")
		location, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return util.NewResult(false, fmt.Sprintf("Could not parse location of %s: '%s'", name, raw))
		}
		locations = append(locations, location)
	}
	slices.Sort(locations)

	expected := []int64{1, 2, 3}
	if !slices.Equal(locations, expected) {
		return util.NewResult(false, fmt.Sprintf("Reassigned table numbers should be %v, got %v", expected, locations))
	}

	return util.ResultOk()
}

// SetTracksResizesTrackViews verifies new tracks get the default view count and
// removing tracks truncates the view list.
func SetTracksResizesTrackViews(context *util.Context) util.Result {
	// Start from no tracks.
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/tracks", util.H{"tracks": []string{}}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to clear tracks")
	}

	res := util.PostRequest(context.Logger, "/admin/tracks", util.H{
		"tracks": []string{"AI", "Web"},
	}, util.AdminAuth())
	if !util.IsOk(res) {
		return util.NewResult(false, "POST /admin/tracks failed: "+res)
	}

	options, raw := getAdminOptions(context)
	if !slices.Equal(options.Tracks, []string{"AI", "Web"}) {
		return util.NewResult(false, fmt.Sprintf("tracks should be [AI Web], got %v: %s", options.Tracks, raw))
	}
	if !slices.Equal(options.TrackViews, []int64{3, 3}) {
		return util.NewResult(false, fmt.Sprintf("new tracks should get the default 3 views, got %v", options.TrackViews))
	}

	// Removing a track truncates the views list to match.
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/tracks", util.H{"tracks": []string{"AI"}}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to remove a track")
	}
	options, raw = getAdminOptions(context)
	if !slices.Equal(options.TrackViews, []int64{3}) {
		return util.NewResult(false, fmt.Sprintf("removing a track should leave one view count, got %v: %s", options.TrackViews, raw))
	}

	status, res := util.PostRequestWithStatus(context.Logger, "/admin/tracks", util.H{}, util.AdminAuth())
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("missing tracks field should return 400, got %d: %s", status, res))
	}

	return util.ResultOk()
}

// SetTrackViewsValidatesLength verifies track views persist only when the list
// is the same length as the track list.
func SetTrackViewsValidatesLength(context *util.Context) util.Result {
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/tracks", util.H{
		"tracks": []string{"AI", "Web", "Data"},
	}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to set three tracks")
	}

	res := util.PostRequest(context.Logger, "/admin/track-views", util.H{
		"track_views": []int64{1, 2, 3},
	}, util.AdminAuth())
	if !util.IsOk(res) {
		return util.NewResult(false, "POST /admin/track-views failed: "+res)
	}

	options, raw := getAdminOptions(context)
	if !slices.Equal(options.TrackViews, []int64{1, 2, 3}) {
		return util.NewResult(false, fmt.Sprintf("track_views should be [1 2 3], got %v: %s", options.TrackViews, raw))
	}

	status, res := util.PostRequestWithStatus(context.Logger, "/admin/track-views", util.H{
		"track_views": []int64{1, 2},
	}, util.AdminAuth())
	if status != 400 {
		return util.NewResult(false, fmt.Sprintf("track_views shorter than tracks should return 400, got %d: %s", status, res))
	}

	return util.ResultOk()
}

// ReassignedGroupsAreBalanced verifies that reassigning judges spreads them
// evenly across the configured groups (B2). Before the fix every judge landed
// in the same group because the chosen group's count was decremented.
func ReassignedGroupsAreBalanced(context *util.Context) util.Result {
	// Reassign touches every non-track judge, so start from a known set.
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/reset", util.H{"type": "judges"}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to reset judges")
	}
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/num-groups", util.H{"num_groups": 3}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to set num_groups to 3")
	}
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/options", util.H{"multi_group": true}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to enable multi_group")
	}

	emails := make([]string, 9)
	for i := range emails {
		emails[i] = fmt.Sprintf("reassign_judge_%d@example.com", i+1)
		if res := addJudgeOnly(context, fmt.Sprintf("Reassign Judge %d", i+1), emails[i]); !res.Success {
			return res
		}
	}

	reassignRes := util.PostRequest(context.Logger, "/judge/reassign", nil, util.AdminAuth())
	// Restore the default setting regardless of the outcome.
	restoreRes := util.PostRequest(context.Logger, "/admin/options", util.H{"multi_group": false}, util.AdminAuth())
	if !util.IsOk(reassignRes) {
		return util.NewResult(false, "POST /judge/reassign failed: "+reassignRes)
	}
	if !util.IsOk(restoreRes) {
		return util.NewResult(false, "Failed to disable multi_group: "+restoreRes)
	}

	listRes := util.GetRequest(context.Logger, "/judge/list", util.AdminAuth())
	counts := make(map[int64]int)
	for _, email := range emails {
		groups, res := judgeGroups(listRes, []string{email})
		if !res.Success {
			return res
		}
		counts[groups[0]]++
	}
	for group := int64(0); group < 3; group++ {
		if counts[group] != 3 {
			return util.NewResult(false, fmt.Sprintf("9 judges should be split 3/3/3, group %d has %d: %v", group, counts[group], counts))
		}
	}
	if len(counts) != 3 {
		return util.NewResult(false, fmt.Sprintf("judges should only be placed in groups 0-2, got %v", counts))
	}

	return util.ResultOk()
}

// SetTracksPreservesViewsByName verifies that reordering tracks keeps each
// track's view count with the track and that new tracks get the default (B3).
func SetTracksPreservesViewsByName(context *util.Context) util.Result {
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/tracks", util.H{"tracks": []string{}}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to clear tracks")
	}
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/tracks", util.H{"tracks": []string{"AI", "Web"}}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to set initial tracks")
	}
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/track-views", util.H{"track_views": []int64{1, 2}}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to set track views")
	}

	// Reorder the tracks. Views must follow the track name, not the position.
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/tracks", util.H{"tracks": []string{"Web", "AI"}}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to reorder tracks")
	}
	options, raw := getAdminOptions(context)
	if !slices.Equal(options.Tracks, []string{"Web", "AI"}) {
		return util.NewResult(false, fmt.Sprintf("tracks should be [Web AI], got %v: %s", options.Tracks, raw))
	}
	if !slices.Equal(options.TrackViews, []int64{2, 1}) {
		return util.NewResult(false, fmt.Sprintf("track views should follow the track names and be [2 1], got %v: %s", options.TrackViews, raw))
	}

	// A newly added track gets the default view count.
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/tracks", util.H{"tracks": []string{"Web", "AI", "Data"}}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to add a track")
	}
	options, raw = getAdminOptions(context)
	if !slices.Equal(options.TrackViews, []int64{2, 1, 3}) {
		return util.NewResult(false, fmt.Sprintf("new track should default to 3 views, got %v: %s", options.TrackViews, raw))
	}

	// Leave the shared options clean for any later tests.
	if !util.IsOk(util.PostRequest(context.Logger, "/admin/tracks", util.H{"tracks": []string{}}, util.AdminAuth())) {
		return util.NewResult(false, "Failed to clear tracks during cleanup")
	}

	return util.ResultOk()
}

// --- Helpers ---

// getAdminOptions fetches and parses /admin/options.
func getAdminOptions(context *util.Context) (adminOptionsResponse, string) {
	raw := util.GetRequest(context.Logger, "/admin/options", util.AdminAuth())
	var options adminOptionsResponse
	json.Unmarshal([]byte(raw), &options)
	return options, raw
}

// addJudgeOnly creates a judge through the admin API without logging in.
func addJudgeOnly(context *util.Context, name string, email string) util.Result {
	res := util.PostRequest(context.Logger, "/judge/new", util.H{
		"name":    name,
		"email":   email,
		"track":   "",
		"notes":   "",
		"no_send": true,
	}, util.AdminAuth())
	return util.AssertOk(res, "Failed to create judge '"+name+"': "+res)
}

// createTestProject adds a project and returns its ID.
func createTestProject(context *util.Context, name string) (string, util.Result) {
	res := util.PostRequest(context.Logger, "/project/new", util.H{
		"name":           name,
		"description":    "Created by the integration test suite",
		"url":            "https://example.com",
		"try_link":       "",
		"video_link":     "",
		"challenge_list": "",
	}, util.AdminAuth())
	if !util.IsOk(res) {
		return "", util.NewResult(false, "Failed to add project '"+name+"': "+res)
	}
	return findProjectIDByName(context, name)
}

// judgeGroups returns the current group of each judge, in the given order.
func judgeGroups(listRes string, emails []string) ([]int64, util.Result) {
	groups := make([]int64, 0, len(emails))
	for _, email := range emails {
		raw := findJudgeFieldByEmail(listRes, email, "group")
		group, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, util.NewResult(false, fmt.Sprintf("Could not parse group of judge %s: '%s'", email, raw))
		}
		groups = append(groups, group)
	}
	return groups, util.ResultOk()
}
