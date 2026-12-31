package judging

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"server/database"
	"server/models"
	"server/util"
	"slices"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// ErrProjectNotFound is returned when a judge's current project no longer
// exists in the database (for example, because an admin deleted it).
var ErrProjectNotFound = errors.New("project no longer exists")

// DefaultTrackViews is used when a judge's track or its configured view count
// is missing, so a renamed or removed track cannot panic /judge/next.
const DefaultTrackViews = int64(3)

// absentHideThreshold is the number of times a project may be marked absent
// before it is automatically hidden.
const absentHideThreshold = int64(3)

func SkipCurrentProject(db *mongo.Database, judge *models.Judge, comps *Comparisons, reason string, getNew bool) error {
	return database.WithTransaction(db, func(sc mongo.SessionContext) error {
		return SkipCurrentProjectWithTx(db, sc, judge, comps, reason, getNew)
	})
}

// SkipCurrentProjectWithTx skips the current project for a judge.
// This is in the judging module instead of the database module to avoid dependency cycles.
// This should be run in a transaction.
func SkipCurrentProjectWithTx(db *mongo.Database, ctx context.Context, judge *models.Judge, comps *Comparisons, reason string, getNew bool) error {
	// Get skipped project from database
	skippedProject, err := database.FindProject(db, ctx, judge.Current)
	if err != nil {
		return fmt.Errorf("error finding skipped project in database: %w", err)
	}
	if skippedProject == nil {
		return ErrProjectNotFound
	}

	// Create a new skip object
	skip, err := models.NewFlag(skippedProject, judge, reason)
	if err != nil {
		return fmt.Errorf("error creating flag object: %w", err)
	}

	// Add skipped project to flags database
	err = database.InsertFlag(db, ctx, skip)
	if err != nil {
		return fmt.Errorf("error inserting flag into database: %w", err)
	}

	// Update the judge
	update := gin.H{
		"$set": gin.H{"current": nil, "last_activity": util.Now()},
	}
	// Add to flagged project if reason is not busy or absent
	if reason != "busy" && reason != "absent" {
		update["$push"] = gin.H{"flagged": skippedProject.Id}
	}

	_, err = db.Collection("judges").UpdateOne(
		ctx,
		gin.H{"_id": judge.Id},
		update,
	)
	if err != nil {
		return err
	}

	// Hide the project if it has been skipped for absent 3 times
	if reason == "absent" {
		err = HideAbsentProject(db, ctx, skippedProject)
		if err != nil {
			return fmt.Errorf("error hiding absent project: %w", err)
		}
	}

	// Don't get a new project if we're not supposed to
	if !getNew {
		return nil
	}

	// Get a new project
	project, err := PickNextProject(db, ctx, judge, comps)
	if err != nil {
		return err
	}

	if project == nil {
		return nil
	}

	// Update the judge
	return database.UpdateAfterPicked(db, ctx, project, judge)
}

// HideAbsentProject records an absent skip and hides a project if it has been
// absent 3 times. The count is incremented atomically so two concurrent absent
// skips cannot both read a value below the threshold and miss the hide.
func HideAbsentProject(db *mongo.Database, ctx context.Context, project *models.Project) error {
	projectId := &project.Id

	// Atomically increment the absent count and get the updated document
	var updated models.Project
	err := db.Collection("projects").FindOneAndUpdate(
		ctx,
		gin.H{"_id": projectId},
		gin.H{"$inc": gin.H{"absent_count": 1}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return fmt.Errorf("error incrementing absent count: %w", ErrProjectNotFound)
		}
		return fmt.Errorf("error incrementing absent count: %w", err)
	}

	// Already hidden by another request
	if !updated.Active {
		return nil
	}

	// If fewer than 3 absences, don't do anything
	if updated.AbsentCount < absentHideThreshold {
		return nil
	}

	// Hide the project and reset the counter so unhiding starts fresh
	err = database.SetProjectHiddenAfterAbsence(db, ctx, projectId)
	if err != nil {
		return fmt.Errorf("Error hiding project: %w", err)
	}

	// Delete all absent flags
	err = database.DeleteAbsentFlags(db, ctx, projectId)
	if err != nil {
		return fmt.Errorf("Error deleting absent flags: %w", err)
	}

	// Add a flag to notate that we are automatically hiding the project
	hideFlag, err := models.NewFlag(project, models.NewDummyJudge(), "hidden-absent")
	if err != nil {
		return fmt.Errorf("error creating hidden flag object: %w", err)
	}
	err = database.InsertFlag(db, ctx, hideFlag)
	if err != nil {
		return fmt.Errorf("error inserting hidden flag into database: %w", err)
	}

	return nil
}

// MoveJudgeGroup will increment the count of projects they've seen in the current group,
// then moves a judge to a new group if they've seen n projects in their current group,
// where n is either the count or the proportion of projects in the group.
func MoveJudgeGroup(db *mongo.Database, ctx context.Context, judge *models.Judge, options *models.Options) error {
	// Get the number of projects in the group
	numProjects, err := database.GetNumProjectsInGroup(db, ctx, judge.Group)
	if err != nil {
		return fmt.Errorf("error getting number of projects in group: %w", err)
	}

	// Increment the count of projects seen in the group
	judge.GroupSeen++

	// If the group has no projects or groups are misconfigured, don't advance
	if numProjects <= 0 || options.NumGroups <= 0 {
		return nil
	}

	// If the judge has seen more than the proportion of projects in the group, move them to a new group
	if float64(judge.GroupSeen)/float64(numProjects) >= options.AutoSwitchProp {
		judge.Group = (judge.Group + 1) % options.NumGroups
		judge.GroupSeen = 0
	}

	return nil
}

// PickNextProject - Picks the next project for the judge to judge.
// To do this:
//  1. Get all available projects
//  2. If there are no projects, clear busy flags and retry once
//  3. If judging a track, simply pick the next project in order
//  4. If any project is prioritized and on the list, return that
//  5. Narrow to the projects with the fewest views
//  6. If those projects have been seen fewer than min views, return one of them
//  7. Otherwise, pick the project with the minimum number of comparisons with
//     every other project the judge has seen
func PickNextProject(db *mongo.Database, ctx context.Context, judge *models.Judge, comps *Comparisons) (*models.Project, error) {
	// Get items
	items, err := FindAvailableItems(db, ctx, judge)
	if err != nil {
		return nil, err
	}

	// If there are no items, the judge may have marked every remaining project
	// as busy. Busy flags are cleared on finish, which cannot happen while
	// nothing is assigned, so clear them and retry once.
	if len(items) == 0 {
		hasBusy, err := judgeHasBusyFlags(db, ctx, judge)
		if err != nil {
			return nil, err
		}
		if hasBusy {
			err = database.ResetBusyProjectListForJudge(db, ctx, judge)
			if err != nil {
				return nil, fmt.Errorf("error resetting busy project list: %w", err)
			}
			items, err = FindAvailableItems(db, ctx, judge)
			if err != nil {
				return nil, err
			}
		}
	}

	// If there are still no items, return nil
	if len(items) == 0 {
		return nil, nil
	}

	// If there is only one item, return that
	if len(items) == 1 {
		return items[0], nil
	}

	// Get options from the db
	options, err := database.GetOptions(db, ctx)
	if err != nil {
		return nil, err
	}

	// If judging a track, simply pick the next project
	if judge.Track != "" {
		return GetNextFreeProject(judge.LastLocation, items)
	}

	// Get prioritized projects. Priorities are checked before the minimum-views
	// filter so an admin-prioritized project can override it.
	prioritizedProjects, err := database.GetPrioritizedProjects(db, ctx)
	if err != nil {
		return nil, err
	}

	// If any prioritized projects are in the list, return the first one
	for _, proj := range prioritizedProjects {
		for _, item := range items {
			if item.Id == proj.Id {
				return item, nil
			}
		}
	}

	// Narrow to the projects with the fewest views
	minSeen := items[0].Seen
	for _, proj := range items[1:] {
		if proj.Seen < minSeen {
			minSeen = proj.Seen
		}
	}
	minViewItems := make([]*models.Project, 0, len(items))
	for _, proj := range items {
		if proj.Seen == minSeen {
			minViewItems = append(minViewItems, proj)
		}
	}
	items = minViewItems

	// Shuffle items so ties are broken randomly
	for i := range items {
		j := rand.Intn(i + 1)
		items[i], items[j] = items[j], items[i]
	}

	// If any items have not been seen minViews times, return one of them
	if minSeen < options.MinViews {
		return items[0], nil
	}

	// Otherwise, pick the project that has been compared to other projects the least
	return comps.FindLeastCompared(items, judge.SeenProjects), nil
}

// judgeHasBusyFlags reports whether a judge currently has any busy flags.
func judgeHasBusyFlags(db *mongo.Database, ctx context.Context, judge *models.Judge) (bool, error) {
	flags, err := database.FindFlagsByJudge(db, ctx, judge)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(flags, func(flag *models.Flag) bool {
		return flag.Reason == "busy"
	}), nil
}

// FindAvailableItems - List of projects to pick from for the judge.
// Find all projects that are higher priority with the following heuristic:
//  1. Ignore all projects that are inactive
//  2. Filter out all projects that the judge has already seen
//  3. Filter out all projects that the judge has flagged (except for busy projects)
//  4. Filter out all projects that is not in the judge's track (if tracks are enabled and the user has a track)
//  5. If tracks are enabled, filter out all track projects that have been seen >track_views[track] times
//  6. Filter out projects that are currently being judged (if no projects remain after filter, ignore step)
//  7. If judging a track, return at this point (ignore last conditions)
//  8. Filter out projects not in the judge's group (if no projects remain after filter, try subsequent groups until a project is found OR all projects have been judged)
func FindAvailableItems(db *mongo.Database, ctx context.Context, judge *models.Judge) ([]*models.Project, error) {
	// Get the list of all active projects
	projects, err := database.FindActiveProjects(db, ctx)
	if err != nil {
		return nil, err
	}

	// If there are no projects, return an empty list
	if len(projects) == 0 {
		return []*models.Project{}, nil
	}

	// Get all flags for the judge
	flags, err := database.FindFlagsByJudge(db, ctx, judge)
	if err != nil {
		return nil, err
	}

	// Get the options
	options, err := database.GetOptions(db, ctx)
	if err != nil {
		return nil, err
	}

	// Create a set of voted, skipped, and flagged projects
	done := make(map[string]bool)
	for _, proj := range judge.SeenProjects {
		done[proj.ProjectId.Hex()] = true
	}
	for _, f := range judge.Flagged {
		done[f.Hex()] = true
	}
	for _, flag := range flags {
		done[flag.ProjectId.Hex()] = true
	}

	// Filter out all projects that the judge has skipped or voted on
	var filteredProjects []*models.Project
	for _, proj := range projects {
		if !done[proj.Id.Hex()] {
			filteredProjects = append(filteredProjects, proj)
		}
	}
	projects = filteredProjects

	// Get all projects currently being judged
	busyProjects, err := database.FindBusyProjects(db, ctx)
	if err != nil {
		return nil, err
	}

	// Filter out all projects that are not in the judge's track
	// Also filter out all track projects that have been seen >2 times OR is currently being judged by a track judge
	if options.JudgeTracks && judge.Track != "" {
		var trackProjects []*models.Project
		viewCount := DefaultTrackViews
		trackIndex := slices.Index(options.Tracks, judge.Track)
		if trackIndex >= 0 && trackIndex < len(options.TrackViews) {
			viewCount = options.TrackViews[trackIndex]
		}
		for _, proj := range projects {
			if slices.Contains(proj.ChallengeList, judge.Track) {
				// If currently being judged by the last track judge, do not assign
				if proj.TrackSeen[judge.Track] == viewCount-1 && busyProjects[proj.Id] == judge.Track {
					continue
				}

				// Otherwise, only add to list if seen < track_view times
				if proj.TrackSeen[judge.Track] < viewCount {
					trackProjects = append(trackProjects, proj)
				}
			}
		}
		projects = trackProjects
	}

	// If there are no projects, return an empty list
	// This means that the judge has seen or skipped (except for busy reason) all projects
	if len(projects) == 0 {
		return []*models.Project{}, nil
	}

	// Filter out projects that are currently being judged
	// If all projects are busy, ignore this condition
	var freeProjects []*models.Project
	for _, proj := range projects {
		if _, ok := busyProjects[proj.Id]; !ok {
			freeProjects = append(freeProjects, proj)
		}
	}
	if len(freeProjects) > 0 {
		projects = freeProjects
	}

	// If track judging, ignore last conditions
	if judge.Track != "" {
		return projects, nil
	}

	// Group checking logic
	if options.MultiGroup {
		if options.NumGroups <= 0 {
			return projects, nil
		}
		attempts := int64(0)
		for {
			// Filter out projects not in judge's group
			var groupProjects []*models.Project
			for _, proj := range projects {
				if proj.Group == judge.Group {
					groupProjects = append(groupProjects, proj)
				}
			}

			// If projects exitst, return them
			if len(groupProjects) > 0 {
				projects = groupProjects
				break
			}

			// If no projects exist, move to the next group
			judge.Group = (judge.Group + 1) % options.NumGroups
			judge.GroupSeen = 0
			if err := database.SetJudgeGroup(db, ctx, &judge.Id, judge.Group); err != nil {
				return nil, fmt.Errorf("error updating judge group: %w", err)
			}
			attempts++

			// If we've tried all groups, break
			if attempts >= options.NumGroups {
				break
			}
		}
	}

	return projects, nil
}

// GetNextFreeProject - Get the next project in front of the current judges' table number
func GetNextFreeProject(currTableNum int64, projects []*models.Project) (*models.Project, error) {
	// No projects to pick from
	if len(projects) == 0 {
		return nil, nil
	}

	// If last location is -1, pick a random project
	if currTableNum == -1 {
		return projects[rand.Intn(len(projects))], nil
	}

	// Sort projects by table number
	slices.SortStableFunc(projects, func(a, b *models.Project) int {
		return int(a.Location - b.Location)
	})

	// Get the next project that is not currently being judged
	for _, proj := range projects {
		if proj.Location > currTableNum {
			return proj, nil
		}
	}

	// This means that the judge is at the last table number; return the first project
	return projects[0], nil
}
