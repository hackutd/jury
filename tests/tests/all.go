package tests

import (
	"encoding/json"
	"regexp"
	"tests/util"
	"time"
)

// jsonUnmarshalList is a shared helper used across test files to parse JSON arrays
func jsonUnmarshalList(body string, v any) error {
	return json.Unmarshal([]byte(body), v)
}

// Test is a single named integration test.
type Test struct {
	Name string
	Fn   func(*util.Context) util.Result
}

// TestGroup is an ordered group of tests that share a setup function.
// Tests run in slice order: a map would randomize it on every run, which makes
// failures against the shared database intermittent and hard to reproduce.
type TestGroup struct {
	Name  string
	Setup func(*util.Context) util.Result
	Tests []Test
}

// RunTests runs every test selected by TEST_FILTER and returns the number of
// failures. A group whose setup, database reset or any test fails contributes
// to the count, so main can exit non-zero.
func RunTests(context *util.Context) int {
	tests := []TestGroup{
		{
			Name: "Smoke Tests",
			Tests: []Test{
				{Name: "Heartbeat", Fn: Heartbeat},
				{Name: "Admin Login", Fn: SmokeAdminLogin},
				{Name: "Admin Auth", Fn: SmokeAdminAuth},
			},
		},
		{
			Name: "Auth & Access Control",
			Tests: []Test{
				{Name: "Unauthenticated Requests Rejected", Fn: UnauthenticatedRequestsRejected},
				{Name: "Invalid Judge Token Rejected", Fn: InvalidJudgeAuth},
				{Name: "Judge Token Cannot Access Admin Routes", Fn: JudgeTokenCannotAccessAdminRoutes},
				{Name: "Admin Credentials Cannot Act As Judge", Fn: AdminAuthWithJudgeEndpoint},
				{Name: "Empty Bearer Token Rejected", Fn: EmptyBearerTokenRejected},
				{Name: "Empty Bearer Token Cannot Access Judge Routes", Fn: EmptyBearerTokenCannotAccessJudgeRoutes},
				{Name: "Bearer Prefix Only Rejected", Fn: BearerPrefixOnlyRejected},
				{Name: "Uninitialized Judge Cannot Be Impersonated", Fn: UninitializedJudgeCannotBeImpersonated},
				{Name: "Concurrent Logins Do Not Crash Server", Fn: ConcurrentLoginsDoNotCrashServer},
			},
		},
		{
			Name: "Judge CRUD",
			Tests: []Test{
				{Name: "Judge Login With Valid Code", Fn: JudgeLoginWithValidCode},
				{Name: "Judge Login With Invalid Code", Fn: JudgeLoginWithInvalidCode},
				{Name: "Add And Delete Judge", Fn: AddAndDeleteJudge},
				{Name: "Edit Judge", Fn: EditJudge},
				{Name: "Hide Judge", Fn: HideJudge},
				{Name: "Judge Welcome Flow", Fn: JudgeWelcomeFlow},
				{Name: "Judge Stats Reflect Additions", Fn: JudgeStatsReflectAdditions},
				{Name: "QR Check Empty Code Rejected", Fn: QRCheckEmptyCodeRejected},
				{Name: "QR Check Track Empty Code Rejected", Fn: QRCheckTrackEmptyCodeRejected},
				{Name: "QR Add Empty Code Does Not Create Judge", Fn: QRAddEmptyCodeDoesNotCreateJudge},
				{Name: "QR Add Garbage Code Does Not Create Judge", Fn: QRAddGarbageCodeDoesNotCreateJudge},
				{Name: "QR Add Invalid Email Rejected", Fn: QRAddInvalidEmailRejected},
				{Name: "QR Valid Flow Still Works", Fn: QRValidFlowStillWorks},
			},
		},
		{
			Name: "Project CRUD",
			Tests: []Test{
				{Name: "Add Project", Fn: AddProject},
				{Name: "Add And Delete Project", Fn: AddAndDeleteProject},
				{Name: "Delete Non-Existent Project", Fn: DeleteNonExistentProject},
				{Name: "Edit Project", Fn: EditProject},
				{Name: "Hide Project", Fn: HideProject},
				{Name: "Prioritize Project", Fn: PrioritizeProject},
				{Name: "Move Project To Table", Fn: MoveProject},
				{Name: "Public Project List Accessible", Fn: PublicProjectListIsAccessible},
				{Name: "Project Stats Reflect Additions", Fn: ProjectStatsReflectAdditions},
			},
		},
		{
			Name:  "Judging Workflow",
			Setup: JudgingTestSetup,
			Tests: []Test{
				{Name: "Judging Standard Path", Fn: JudgingStandardPath},
				{Name: "Judge Does Not Repeat Projects", Fn: JudgeDoesNotRepeatProjects},
				{Name: "Skip Project Creates Flag", Fn: SkipProjectCreatesFlag},
				{Name: "Judge Rank Projects", Fn: JudgeRankProjects},
				{Name: "Star Project", Fn: StarProject},
				{Name: "Judge Notes Update", Fn: JudgeNotesUpdate},
				{Name: "Judge Next With No Projects", Fn: JudgeNextWithNoActiveProjects},
				{Name: "Concurrent Finish Records One Seen Project", Fn: ConcurrentFinishRecordsOneSeenProject},
				{Name: "Concurrent Skip Creates One Flag", Fn: ConcurrentSkipCreatesOneFlag},
			},
		},
		{
			Name:  "Judging Correctness",
			Setup: JudgingTestSetup,
			Tests: []Test{
				{Name: "Busy Skip Does Not Starve Judge", Fn: BusySkipDoesNotStarveJudge},
				{Name: "Prioritized Project Overrides Min Views", Fn: PrioritizedProjectOverridesMinViews},
				{Name: "Rank Rejects Invalid Projects", Fn: RankRejectsInvalidProjects},
				{Name: "Notes Update Targets One Project", Fn: NotesUpdateTargetsOnlyThatProject},
				{Name: "Third Absence Hides Project", Fn: ThirdAbsenceHidesProject},
				{Name: "Delete Current Project Recovers Judge", Fn: DeleteCurrentProjectRecoversJudge},
				{Name: "Finish Deleted Project Returns Conflict", Fn: FinishDeletedProjectReturnsConflict},
				{Name: "Removed Track Does Not Break Judge Next", Fn: RemovedTrackDoesNotBreakJudgeNext},
			},
		},
		{
			Name: "Clock & Admin Settings",
			Tests: []Test{
				{Name: "Clock Pause And Unpause", Fn: ClockPauseUnpause},
				{Name: "Clock Reset", Fn: ClockReset},
				{Name: "Admin Started Reflects Clock", Fn: AdminStartedReflectsClockState},
				{Name: "Get Options Returns Valid Structure", Fn: GetOptionsReturnsValidStructure},
				{Name: "Options Default Missing Fields", Fn: OptionsDefaultsForMissingFields},
				{Name: "Set And Get Judging Timer", Fn: SetAndGetJudgingTimer},
				{Name: "Set Min Views", Fn: SetMinViews},
				{Name: "Deliberation Toggle", Fn: DeliberationToggle},
				{Name: "Block Reqs Toggle", Fn: BlockReqsToggle},
			},
		},
		{
			Name: "CSV & Devpost Imports",
			Tests: []Test{
				{Name: "Project CSV Import", Fn: ProjectCsvImport},
				{Name: "Devpost CSV Import", Fn: DevpostCsvImport},
				{Name: "Judge CSV Import", Fn: JudgeCsvImport},
				{Name: "Malformed Project CSV Rejected", Fn: MalformedProjectCsvRejected},
				{Name: "Invalid Judge Email CSV Rejected", Fn: InvalidJudgeEmailCsvRejected},
			},
		},
		{
			Name: "Admin Groups & Tracks",
			Tests: []Test{
				{Name: "Set Num Groups Updates Options", Fn: SetNumGroupsUpdatesOptions},
				{Name: "Set Group Sizes Updates Options", Fn: SetGroupSizesUpdatesOptions},
				{Name: "Set Max Reqs Updates Options", Fn: SetMaxReqsUpdatesOptions},
				{Name: "Group Info Reflects Settings", Fn: GroupInfoReflectsSettings},
				{Name: "Swap Judge Groups Wraps", Fn: SwapJudgeGroupsWraps},
				{Name: "Move Judge To Group", Fn: MoveJudgeToGroup},
				{Name: "Move Selected Judges To Group", Fn: MoveSelectedJudgesToGroup},
				{Name: "Move Project To Group", Fn: MoveProjectToGroup},
				{Name: "Move Selected Projects To Group", Fn: MoveSelectedProjectsToGroup},
				{Name: "Reassign Project Numbers", Fn: ReassignProjectNumbers},
				{Name: "Set Tracks Resizes Track Views", Fn: SetTracksResizesTrackViews},
				{Name: "Set Track Views Validates Length", Fn: SetTrackViewsValidatesLength},
				{Name: "Reassign Groups Spreads Judges", Fn: ReassignedGroupsAreBalanced},
				{Name: "Set Tracks Preserves Views By Name", Fn: SetTracksPreservesViewsByName},
			},
		},
		{
			Name:  "Exports & Judging Extras",
			Setup: JudgingTestSetup,
			Tests: []Test{
				{Name: "Export Judges CSV", Fn: ExportJudgesCsv},
				{Name: "Export Projects CSV", Fn: ExportProjectsCsv},
				{Name: "Export Projects By Challenge Zip", Fn: ExportProjectsByChallengeZip},
				{Name: "Export Rankings CSV", Fn: ExportRankingsCsv},
				{Name: "Judged Project Lookup", Fn: JudgedProjectLookup},
				{Name: "Project Count Reflects Projects", Fn: ProjectCountReflectsProjects},
				{Name: "Challenges List Exposes Challenge", Fn: ChallengesListExposesChallenge},
				{Name: "Remove Flag Deletes Flag", Fn: RemoveFlagDeletesFlag},
				{Name: "Clock Backup Persists State", Fn: ClockBackupPersistsState},
				{Name: "Copeland Scores Match Ranking", Fn: CopelandScoresMatchRanking},
			},
		},
	}

	// TEST_FILTER narrows a run to matching tests without editing this file.
	filter, err := compileTestFilter(util.GetOptEnv("TEST_FILTER", ""))
	if err != nil {
		context.Logger.Log(util.Error, "Invalid TEST_FILTER regular expression: %s\n", err.Error())
		return 1
	}
	if filter != nil {
		context.Logger.Log(util.Info, "Filtering tests with TEST_FILTER=%q\n", filter.String())
	}

	totalErrors := 0
	matchedTests := 0

	for _, group := range tests {
		groupTests := selectTests(group, filter)
		if len(groupTests) == 0 {
			continue
		}
		matchedTests += len(groupTests)

		context.Logger.Log(util.Info, "\n%s\n------------------\n", group.Name)
		context.Logger.Log(util.Info, "Date/time: %s\n", util.GetDateTime())
		context.Logger.Log(util.Info, "Found %d tests\n", len(groupTests))
		context.Logger.Log(util.Info, "Running tests...\n")
		context.Logger.Log(util.Info, "------------------\n")

		// Reset database before each test group run
		context.Logger.LogLn(util.Info, "Resetting database")
		if res := util.ResetDatabase(context.Logger); !res.Success {
			context.Logger.Log(util.Error, "\tFAILED: %s\n", res.Message)
			context.Logger.LogLn(util.Info, "------------------")
			context.Logger.LogLn(util.Error, "Could not run tests due to failure of database reset")
			context.Logger.LogLn(util.Info, "------------------\n")
			totalErrors++
			continue
		}
		context.Logger.LogLn(util.Info, "\tSuccess")

		errors := 0

		// Run the setup script if it exists
		// If it fails, assume we cannot continue this test set
		if group.Setup != nil {
			context.Logger.LogLn(util.Info, "Running setup")
			res := group.Setup(context)
			if !res.Success {
				context.Logger.Log(util.Error, "\tFAILED: %s\n", res.Message)
				context.Logger.LogLn(util.Info, "------------------")
				context.Logger.LogLn(util.Error, "Could not run tests due to failure of setup script")
				context.Logger.LogLn(util.Info, "------------------\n")
				totalErrors++
				continue
			}
			context.Logger.LogLn(util.Info, "\tSuccess")
			time.Sleep(100 * time.Millisecond)
		}

		for _, test := range groupTests {
			context.Logger.Log(util.Info, "Running test: %s\n", test.Name)
			res := test.Fn(context)
			if !res.Success {
				context.Logger.Log(util.Error, "\tFAILED: %s\n", res.Message)
				errors++
			} else {
				context.Logger.LogLn(util.Info, "\tPassed")
			}

			// Add delay between tests
			time.Sleep(100 * time.Millisecond)
		}

		context.Logger.LogLn(util.Info, "------------------")
		if errors == 0 {
			context.Logger.LogLn(util.Info, "All tests passed!")
		} else {
			context.Logger.Log(util.Error, "%d tests failed\n", errors)
		}
		context.Logger.LogLn(util.Info, "------------------\n")

		totalErrors += errors
	}

	if matchedTests == 0 {
		context.Logger.Log(util.Error, "No tests matched TEST_FILTER=%q\n", util.GetOptEnv("TEST_FILTER", ""))
		return 1
	}

	if totalErrors == 0 {
		context.Logger.LogLn(util.Info, "Entire test suite passed!")
	} else {
		context.Logger.Log(util.Error, "There are %d failing tests across the test suite\n", totalErrors)
	}

	return totalErrors
}

// compileTestFilter builds the TEST_FILTER regexp. An empty filter matches
// everything and is returned as nil.
func compileTestFilter(pattern string) (*regexp.Regexp, error) {
	if pattern == "" {
		return nil, nil
	}
	return regexp.Compile(pattern)
}

// selectTests returns the tests that match the filter. A filter matches either
// the test name or the group name, so TEST_FILTER="Judging Workflow" runs the
// whole group.
func selectTests(group TestGroup, filter *regexp.Regexp) []Test {
	if filter == nil {
		return group.Tests
	}

	selected := make([]Test, 0, len(group.Tests))
	groupMatches := filter.MatchString(group.Name)
	for _, test := range group.Tests {
		if groupMatches || filter.MatchString(test.Name) {
			selected = append(selected, test)
		}
	}
	return selected
}
