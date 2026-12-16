package router

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"server/database"
	"server/funcs"
	"server/judging"
	"server/models"
	"server/util"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

var errJudgeNoCurrentProject = errors.New("judge has no current project")

// GET /judge - Endpoint to get the judge from the token
func GetJudge(ctx *gin.Context) {
	// Get the judge from the context (See middleware.go)
	judge := ctx.MustGet("judge").(*models.Judge)

	// Send Judge
	ctx.JSON(http.StatusOK, judge)
}

// POST /judge/new - Endpoint to add a single judge
func AddJudge(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the judge from the request
	var judgeReq models.AddJudgeRequest
	err := ctx.BindJSON(&judgeReq)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Make sure all required request fields are defined
	if judgeReq.Name == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	if judgeReq.Email == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "email is required"})
		return
	}
	if !funcs.CheckEmail(judgeReq.Email) {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid email"})
		return
	}

	var judge *models.Judge
	hostname := util.GetFullHostname(ctx)

	// Run remaining actions in a transaction
	err = database.WithTransaction(state.Db, func(sc mongo.SessionContext) error {
		// Determine group judge should go in
		group := int64(0)
		if judgeReq.Track == "" {
			group, err = database.GetMinJudgeGroup(state.Db, sc)
			if err != nil {
				return fmt.Errorf("error getting judge group: %w", err)
			}
		}

		// Create the judge
		judge, err = models.NewJudge(judgeReq.Name, judgeReq.Email, judgeReq.Track, judgeReq.Notes, group)
		if err != nil {
			return fmt.Errorf("error generating judge code: %w", err)
		}

		// Insert the judge into the database
		err = database.InsertJudge(state.Db, sc, judge)
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		respondWithError(ctx, http.StatusInternalServerError, "", err)
		return
	}

	// Send email after commit (avoid side effects inside retryable tx)
	if !judgeReq.NoSend {
		if err = funcs.SendJudgeEmail(judge, hostname); err != nil {
			state.Logger.AdminLogf("Added judge %s (%s) but failed to send email: %s", judge.Name, judge.Email, err.Error())
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": "judge created but error sending judge email: " + err.Error()})
			return
		}
	}

	// Send OK
	track := judge.Track
	if track == "" {
		track = "general"
	}
	state.Logger.AdminLogf("Added judge %s (%s), track: %s", judge.Name, judge.Email, track)
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

type LoginJudgeRequest struct {
	Code string `json:"code"`
}

// POST /judge/login - Endpoint to login a judge
func LoginJudge(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the judge code from the request
	var loginReq LoginJudgeRequest
	err := ctx.BindJSON(&loginReq)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading request body: " + err.Error()})
		return
	}

	var judge *models.Judge
	var token string
	invalidCode := false

	// Run remaining actions in a transaction
	err = database.WithTransaction(state.Db, func(sc mongo.SessionContext) error {
		// Find judge by code
		foundJudge, err := database.FindJudgeByCode(state.Db, sc, loginReq.Code)
		if err != nil {
			return fmt.Errorf("error finding judge in database: %w", err)
		}
		if foundJudge == nil {
			invalidCode = true
			return httpError(http.StatusBadRequest, "invalid code")
		}

		// Generate random 16-character token for judge
		newToken, err := util.GenerateToken()
		if err != nil {
			return fmt.Errorf("error generating token: %w", err)
		}

		// Update judge in database with new token
		err = database.UpdateJudgeToken(state.Db, sc, &foundJudge.Id, newToken)
		if err != nil {
			return fmt.Errorf("error updating judge in database: %w", err)
		}

		judge = foundJudge
		token = newToken
		return nil
	})
	if err != nil {
		if invalidCode {
			state.Logger.JudgeLogf(nil, "Invalid judge log in attempt")
		}
		respondWithError(ctx, http.StatusInternalServerError, "", err)
		return
	}

	// Send OK
	state.Logger.JudgeLogf(judge, "Log in")
	ctx.JSON(http.StatusOK, gin.H{"token": token})
}

// POST /judge/auth - Check to make sure a judge is authenticated
func JudgeAuthenticated(ctx *gin.Context) {
	// This route will run the middleware first, and if the middleware
	// passes, then that means the judge is authenticated

	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

// POST /judge/csv - Endpoint to add judges from a CSV file
func AddJudgesCsv(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the CSV file from the request
	file, err := ctx.FormFile("csv")
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading CSV file from request: " + err.Error()})
		return
	}

	// Get the form fields from the request
	hasHeader := ctx.PostForm("hasHeader") == "true"
	noSend := ctx.PostForm("noSend") == "true"

	// Open the file
	f, err := file.Open()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error opening CSV file: " + err.Error()})
		return
	}

	// Read the file
	content := make([]byte, file.Size)
	_, err = f.Read(content)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error reading CSV file: " + err.Error()})
		return
	}

	// Parse the CSV file
	judges, err := funcs.ParseJudgeCSV(string(content), hasHeader)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error parsing CSV file: " + err.Error()})
		return
	}

	// Get hostname from request
	hostname := util.GetFullHostname(ctx)

	// Validate all judge emails before DB writes or side effects
	for _, judge := range judges {
		if !funcs.CheckEmail(judge.Email) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid email: " + judge.Email})
			return
		}
	}

	// Do the remaining actions in a transaction
	err = database.WithTransaction(state.Db, func(sc mongo.SessionContext) error {
		// Determine group numbers for the new judges
		groups, err := database.GetNextNJudgeGroups(state.Db, sc, len(judges), false)
		if err != nil {
			return fmt.Errorf("error getting judge groups: %w", err)
		}

		// Assign group numbers to the new judges
		for i, judge := range judges {
			judge.Group = groups[i]
		}

		// Insert judges into the database
		err = database.InsertJudges(state.Db, sc, judges)
		if err != nil {
			return fmt.Errorf("error inserting judges into database: %w", err)
		}

		return nil
	})
	if err != nil {
		respondWithError(ctx, http.StatusInternalServerError, "", err)
		return
	}

	// Send emails after commit (avoid side effects inside retryable tx)
	if !noSend {
		for _, judge := range judges {
			if err = funcs.SendJudgeEmail(judge, hostname); err != nil {
				state.Logger.AdminLogf("Added %d judges from CSV but failed sending email to %s (%s): %s", len(judges), judge.Name, judge.Email, err.Error())
				ctx.JSON(http.StatusInternalServerError, gin.H{"error": "judges created but error sending judge " + judge.Name + " email: " + err.Error()})
				return
			}
		}
	}

	// Send OK
	state.Logger.AdminLogf("Added %d judges from CSV", len(judges))
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

// GET /judge/welcome - Endpoint to check if a judge has read the welcome message
func CheckJudgeReadWelcome(ctx *gin.Context) {
	// Get the judge from the context
	judge := ctx.MustGet("judge").(*models.Judge)

	// Send OK
	if judge.ReadWelcome {
		ctx.JSON(http.StatusOK, gin.H{"ok": 1})
	} else {
		ctx.JSON(http.StatusOK, gin.H{"ok": 0})
	}
}

// POST /judge/welcome - Endpoint to set a judge's readWelcome field to true
func SetJudgeReadWelcome(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the judge from the context
	judge := ctx.MustGet("judge").(*models.Judge)

	// Update judge in database
	err := database.UpdateJudgeReadWelcome(state.Db, ctx, &judge.Id)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error updating judge in database: " + err.Error()})
		return
	}

	// Send OK
	state.Logger.JudgeLogf(judge, "Read welcome message")
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

// GET /judge/list - Endpoint to get a list of all judges
func ListJudges(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get judges from database
	judges, err := database.FindAllJudges(state.Db, ctx)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error finding judges in database: " + err.Error()})
		return
	}

	// Send OK
	ctx.JSON(http.StatusOK, judges)
}

// GET /judge/stats - Endpoint to get stats about the judges
func JudgeStats(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Aggregate judge stats
	stats, err := database.AggregateJudgeStats(state.Db)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error aggregating judge stats: " + err.Error()})
		return
	}

	// Send OK
	ctx.JSON(http.StatusOK, stats)
}

// DELETE /judge/:id - Endpoint to delete a judge
func DeleteJudge(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the judge ID from the URL
	judgeId := ctx.Param("id")

	// Convert judge ID string to ObjectID
	judgeObjectId, err := primitive.ObjectIDFromHex(judgeId)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid judge ID"})
		return
	}

	// Run in transaction
	err = database.WithTransaction(state.Db, func(sc mongo.SessionContext) error {
		// Get judge data
		judge, err := database.FindJudge(state.Db, sc, judgeObjectId)
		if err != nil {
			return fmt.Errorf("could not get judge: %w", err)
		}
		if judge == nil {
			return fmt.Errorf("judge not found")
		}

		// Delete judge from database
		err = database.DeleteJudgeById(state.Db, sc, judgeObjectId)
		if err != nil {
			return fmt.Errorf("error deleting judge from database: %w", err)
		}

		// Decrement the seen number of all projects in the judge's seen_projects array
		err = database.DecrementDeletedJudgeSeen(state.Db, sc, judge)
		if err != nil {
			return fmt.Errorf("could not decrement seen for judged projects: %w", err)
		}

		// Delete all flags for judge
		err = database.DeleteFlagsCascade(state.Db, sc, nil, &judgeObjectId)
		if err != nil {
			return fmt.Errorf("error deleting flags for judge: %w", err)
		}

		return nil
	})
	if err != nil {
		respondWithError(ctx, http.StatusInternalServerError, "", err)
		return
	}

	// Reload comparisons after commit so the deleted judge no longer
	// contributes to the matrix
	if err = judging.ReloadComparisons(state.Db, context.Background(), state.Comps); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error reloading comparisons: " + err.Error()})
		return
	}

	// Send OK
	state.Logger.AdminLogf("Deleted judge %s", judgeId)
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

// POST /judge/next - Endpoint to get the next project for a judge
func GetNextJudgeProject(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the judge from the context
	judge := ctx.MustGet("judge").(*models.Judge)

	var pickedProjectId, pickedProjectName string

	// All judge-state reads/writes happen inside a single transaction.
	// IMPORTANT: do NOT call ctx.JSON inside the callback.
	err := database.WithTransaction(state.Db, func(sc mongo.SessionContext) error {
		// Reset outputs in case the callback is retried.
		pickedProjectId = ""
		pickedProjectName = ""

		options, err := database.GetOptions(state.Db, sc)
		if err != nil {
			return fmt.Errorf("error getting options: %w", err)
		}

		// Re-read the judge inside the transaction so concurrent
		// requests from the same judge see committed state
		freshJudge, err := database.FindJudge(state.Db, sc, judge.Id)
		if err != nil {
			return fmt.Errorf("error finding judge in database: %w", err)
		}
		if freshJudge == nil {
			return errors.New("judge not found in database")
		}

		// If the project is already set (by a diff request)
		if freshJudge.Current != nil {
			pickedProjectId = freshJudge.Current.Hex()
			return nil
		}

		state.Clock.Mutex.Lock()
		running := state.Clock.State.Running
		state.Clock.Mutex.Unlock()
		if !running || options.Deliberation {
			return nil
		}

		project, err := judging.PickNextProject(state.Db, sc, freshJudge, state.Comps)
		if err != nil {
			return fmt.Errorf("error picking next project: %w", err)
		}
		if project == nil {
			return nil
		}

		err = database.UpdateAfterPicked(state.Db, sc, project, freshJudge)
		if err != nil {
			return fmt.Errorf("error updating next project in database: %w", err)
		}

		pickedProjectId = project.Id.Hex()
		pickedProjectName = project.Name
		return nil
	})
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if pickedProjectId == "" {
		ctx.JSON(http.StatusOK, gin.H{})
		return
	}
	if pickedProjectName != "" {
		state.Logger.JudgeLogf(judge, "Picked new project %s (%s)", pickedProjectName, pickedProjectId)
	}
	ctx.JSON(http.StatusOK, gin.H{"project_id": pickedProjectId})
}

// GET /judge/projects - Endpoint to get a list of projects that a judge has seen
func GetJudgeProjects(ctx *gin.Context) {
	// Get the judge from the context
	judge := ctx.MustGet("judge").(*models.Judge)

	// Return the judge's seen projects list
	ctx.JSON(http.StatusOK, judge.SeenProjects)
}

type JudgedProjectWithUrl struct {
	models.JudgedProject
	Url string `bson:"url" json:"url"`
}

func addUrlToJudgedProject(project *models.JudgedProject, url string) *JudgedProjectWithUrl {
	return &JudgedProjectWithUrl{
		JudgedProject: models.JudgedProject{
			ProjectId:   project.ProjectId,
			Name:        project.Name,
			Location:    project.Location,
			Description: project.Description,
			Notes:       project.Notes,
			Starred:     project.Starred,
		},
		Url: url,
	}
}

// GET /judge/project/:id - Gets a project that's been judged by ID
func GetJudgedProject(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the judge from the context
	judge := ctx.MustGet("judge").(*models.Judge)

	// Get the project ID from the URL
	projectId := ctx.Param("id")

	// Search through the judge seen projects for the project ID
	for _, p := range judge.SeenProjects {
		if p.ProjectId.Hex() == projectId {
			// Add URL to judged project
			proj, err := database.FindProject(state.Db, ctx, &p.ProjectId)
			if err != nil {
				ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error getting project url: " + err.Error()})
				return
			}
			jpWithUrl := addUrlToJudgedProject(&p, proj.Url)

			// Parse and send JSON
			ctx.JSON(http.StatusOK, jpWithUrl)
			return
		}
	}

	// Send bad request bc project ID invalid
	ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid project ID"})
}

type SkipRequest struct {
	Reason string `json:"reason"`
}

// POST /judge/skip - Endpoint to skip a project
func JudgeSkip(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the judge from the context
	judge := ctx.MustGet("judge").(*models.Judge)

	// Get the skip reason from the request
	var skipReq SkipRequest
	err := ctx.BindJSON(&skipReq)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading request body: " + err.Error()})
		return
	}

	var skippedId string
	projectMissing := false

	// Run remaining actions in a transaction
	err = database.WithTransaction(state.Db, func(sc mongo.SessionContext) error {
		projectMissing = false

		// Re-read judge inside transaction to avoid stale state
		freshJudge, err := database.FindJudge(state.Db, sc, judge.Id)
		if err != nil {
			return err
		}
		if freshJudge == nil {
			return errors.New("judge not found")
		}
		if freshJudge.Current == nil {
			return errJudgeNoCurrentProject
		}
		skippedId = freshJudge.Current.Hex()

		// The project may have been deleted while the judge was viewing it.
		// Clear the dangling reference and report it cleanly after commit.
		project, err := database.FindProject(state.Db, sc, freshJudge.Current)
		if err != nil {
			return fmt.Errorf("error finding current project: %w", err)
		}
		if project == nil {
			err = database.ClearJudgeCurrent(state.Db, sc, freshJudge.Id)
			if err != nil {
				return fmt.Errorf("error clearing deleted current project: %w", err)
			}
			projectMissing = true
			return nil
		}

		// Check if judging is paused
		options, err := database.GetOptions(state.Db, sc)
		if err != nil {
			return err
		}
		state.Clock.Mutex.Lock()
		newProj := state.Clock.State.Running && !options.Deliberation
		state.Clock.Mutex.Unlock()

		// Skip the project
		return judging.SkipCurrentProjectWithTx(state.Db, sc, freshJudge, state.Comps, skipReq.Reason, newProj)
	})
	if err != nil {
		if errors.Is(err, errJudgeNoCurrentProject) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "judge has no current project"})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if projectMissing {
		ctx.JSON(http.StatusConflict, gin.H{"error": "project no longer exists"})
		return
	}

	// Send OK
	if skipReq.Reason == "busy" {
		state.Logger.JudgeLogf(judge, "Skipped busy project %s", skippedId)
	} else {
		state.Logger.JudgeLogf(judge, "Flagged project %s due to %s", skippedId, skipReq.Reason)
	}
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

// POST /judge/hide/:id - Endpoint to hide a judge
func HideJudge(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get ID from URL
	id := ctx.Param("id")

	// Get ID from body
	var hideReq util.HideRequest
	err := ctx.BindJSON(&hideReq)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading request body: " + err.Error()})
		return
	}

	// Convert ID string to ObjectID
	judgeObjectId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid judge ID"})
		return
	}

	// Hide judge in database
	err = database.SetJudgeActive(state.Db, &judgeObjectId, !hideReq.Hide)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error hiding judge in database: " + err.Error()})
		return
	}

	// Send OK
	action := "Unhid"
	if hideReq.Hide {
		action = "Hid"
	}
	state.Logger.AdminLogf("%s judge %s", action, id)
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

// POST /judge/hide - Endpoint to hide selected judges
func HideSelectedJudges(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the request object
	var hideReq util.HideSelectedRequest
	err := ctx.BindJSON(&hideReq)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading request body: " + err.Error()})
		return
	}

	// Hide judges in database
	err = database.SetJudgesActive(state.Db, hideReq.Items, !hideReq.Hide)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error hiding judges in database: " + err.Error()})
		return
	}

	// Send OK
	action := "Unhid"
	if hideReq.Hide {
		action = "Hid"
	}
	state.Logger.AdminLogf("%s %d judges", action, len(hideReq.Items))
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

// PUT /judge/:id - Endpoint to edit a judge
func EditJudge(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the body content
	var judgeReq models.AddJudgeRequest
	err := ctx.BindJSON(&judgeReq)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading request body: " + err.Error()})
		return
	}

	// Get the judge ID from the path
	judgeId := ctx.Param("id")

	// Convert ID string to ObjectID
	judgeObjectId, err := primitive.ObjectIDFromHex(judgeId)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid judge ID"})
		return
	}

	// Edit judge in database
	err = database.UpdateJudgeBasicInfo(state.Db, &judgeObjectId, &judgeReq)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error editing judge in database: " + err.Error()})
		return
	}

	// Send OK
	state.Logger.AdminLogf("Edited judge %s: %s", judgeId, util.StructToString(judgeReq))
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

type JudgeScoreRequest struct {
	Notes   string `json:"notes"`
	Starred bool   `json:"starred"`
}

// POST /judge/finish - Endpoint to finish judging a project
func JudgeFinish(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the judge from the context
	judge := ctx.MustGet("judge").(*models.Judge)

	// Get the request object
	var scoreReq JudgeScoreRequest
	err := ctx.BindJSON(&scoreReq)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading request body: " + err.Error()})
		return
	}

	// finishedProjId is set inside the txn once we know which project
	// the judge had assigned; empty means the request was a no-op
	// (already finished by a concurrent request).
	var finishedProjId string
	var finishedProjectId primitive.ObjectID
	// prevSeen is the judge's seen list before this project, used to update
	// the comparisons matrix after the transaction commits.
	var prevSeen []models.JudgedProject
	// projectMissing is set when the assigned project was deleted, so the
	// handler can return a clean 409 instead of panicking.
	projectMissing := false
	// deliberationActive lets us distinguish a 400 (operator-disabled
	// scoring) from a 500 (database failure) when we surface the error
	// after the transaction.
	deliberationActive := false

	// IMPORTANT: do NOT call ctx.JSON inside the callback
	err = database.WithTransaction(state.Db, func(sc mongo.SessionContext) error {
		// Reset outputs in case the callback is retried.
		finishedProjId = ""
		finishedProjectId = primitive.NilObjectID
		prevSeen = nil
		projectMissing = false
		deliberationActive = false

		options, err := database.GetOptions(state.Db, sc)
		if err != nil {
			return fmt.Errorf("error getting options: %w", err)
		}
		if options.Deliberation {
			deliberationActive = true
			return errors.New("cannot score due to deliberation mode being enabled")
		}

		// Re-read the judge inside the transaction so concurrent
		// requests from the same judge see committed state
		freshJudge, err := database.FindJudge(state.Db, sc, judge.Id)
		if err != nil {
			return fmt.Errorf("error finding judge in database: %w", err)
		}
		if freshJudge == nil {
			return errors.New("judge not found in database")
		}

		// Already processed by a concurrent request, treat as success
		if freshJudge.Current == nil {
			return nil
		}
		finishedProjId = freshJudge.Current.Hex()

		project, err := database.FindProject(state.Db, sc, freshJudge.Current)
		if err != nil {
			return fmt.Errorf("error finding project in database: %w", err)
		}
		if project == nil {
			// The project was deleted while the judge was viewing it. Clear
			// the dangling reference so the judge can get a new project.
			err = database.ClearJudgeCurrent(state.Db, sc, freshJudge.Id)
			if err != nil {
				return fmt.Errorf("error clearing deleted current project: %w", err)
			}
			projectMissing = true
			return nil
		}

		prevSeen = append([]models.JudgedProject(nil), freshJudge.SeenProjects...)
		finishedProjectId = project.Id
		judgedProject := models.JudgeProjectFromProject(project, scoreReq.Notes, scoreReq.Starred)

		if options.MultiGroup && options.SwitchingMode == "auto" {
			err = judging.MoveJudgeGroup(state.Db, sc, freshJudge, options)
			if err != nil {
				return fmt.Errorf("error moving judge group: %w", err)
			}
		}

		// Recompute aggregate ranking so scores stay current after each finish.
		updated := *freshJudge
		updated.SeenProjects = append(append([]models.JudgedProject(nil), freshJudge.SeenProjects...), *judgedProject)
		rankingsAgg := judging.AggregateRanking(&updated)

		err = database.UpdateAfterSeen(state.Db, sc, freshJudge, judgedProject, rankingsAgg)
		if err != nil {
			return err
		}

		err = database.ResetBusyProjectListForJudge(state.Db, sc, freshJudge)
		if err != nil {
			return fmt.Errorf("error resetting busy project list in database: %w", err)
		}

		return nil
	})
	if err != nil {
		if deliberationActive {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		} else {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	if projectMissing {
		ctx.JSON(http.StatusConflict, gin.H{"error": "project no longer exists"})
		return
	}

	// The transaction has committed, so it is safe to update the in-memory
	// comparisons matrix. Doing this inside the callback would count retries
	// twice.
	if finishedProjectId != primitive.NilObjectID {
		state.Comps.UpdateProjectComparisonCount(prevSeen, finishedProjectId)
	}

	starred := ""
	if scoreReq.Starred {
		starred = " and starred project"
	}
	if finishedProjId != "" {
		state.Logger.JudgeLogf(judge, "Finished judging project %s%s", finishedProjId, starred)
	}
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

type RankRequest struct {
	Ranking []primitive.ObjectID `json:"ranking"`
}

// POST /judge/rank - Update the judge's ranking of projects
func JudgeRank(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the judge from the context
	judge := ctx.MustGet("judge").(*models.Judge)

	// Get the request object
	var rankReq RankRequest
	err := ctx.BindJSON(&rankReq)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading request body: " + err.Error()})
		return
	}

	oldRanks := ""

	// Wrap in transaction
	err = database.WithTransaction(state.Db, func(sc mongo.SessionContext) error {
		oldRanks = ""

		// Get the options and return error if deliberations
		options, err := database.GetOptions(state.Db, sc)
		if err != nil {
			return fmt.Errorf("error getting options: %w", err)
		}
		if options.Deliberation {
			return httpError(http.StatusBadRequest, "cannot score due to deliberation mode being enabled")
		}

		// Re-read the judge inside the transaction so the validation and the
		// stored ranking are based on committed state.
		freshJudge, err := database.FindJudge(state.Db, sc, judge.Id)
		if err != nil {
			return fmt.Errorf("error finding judge in database: %w", err)
		}
		if freshJudge == nil {
			return errors.New("judge not found in database")
		}

		// The ranking must be a duplicate-free subset of the projects the
		// judge has actually seen. Anything else would inflate Copeland scores.
		seen := make(map[primitive.ObjectID]bool, len(freshJudge.SeenProjects))
		for _, p := range freshJudge.SeenProjects {
			seen[p.ProjectId] = true
		}
		rankingSet := make(map[primitive.ObjectID]bool, len(rankReq.Ranking))
		for _, id := range rankReq.Ranking {
			if rankingSet[id] {
				return httpError(http.StatusBadRequest, "ranking contains duplicate projects")
			}
			if !seen[id] {
				return httpError(http.StatusBadRequest, "ranking contains a project the judge has not seen")
			}
			rankingSet[id] = true
		}

		// Capture the old ranking before overwriting it
		oldRanks = util.RankingToString(freshJudge.Rankings)

		// Calculate updated rankings
		freshJudge.Rankings = rankReq.Ranking
		agg := judging.AggregateRanking(freshJudge)

		// Update the judge's ranking
		err = database.UpdateJudgeRanking(state.Db, sc, freshJudge.Id, freshJudge.Rankings, agg)
		if err != nil {
			return fmt.Errorf("error updating judge ranking in database: %w", err)
		}

		return nil
	})
	if err != nil {
		respondWithError(ctx, http.StatusInternalServerError, "", err)
		return
	}

	// Send OK
	state.Logger.JudgeLogf(judge, "Updated rankings from %s to %s", oldRanks, util.RankingToString(rankReq.Ranking))
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

type JudgeStarRequest struct {
	Starred bool `json:"starred"`
}

// PUT /judge/star/:id - Update the judge's star status on a judged project
func JudgeStar(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the judge from the context
	judge := ctx.MustGet("judge").(*models.Judge)

	// Get the project id from the URL
	rawProjectId := ctx.Param("id")
	projectId, err := primitive.ObjectIDFromHex(rawProjectId)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid project ID"})
		return
	}

	// Get the request object
	var starReq JudgeStarRequest
	err = ctx.BindJSON(&starReq)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading request body: " + err.Error()})
		return
	}

	// Wrap in transaction
	err = database.WithTransaction(state.Db, func(sc mongo.SessionContext) error {
		// Get the options and return error if deliberations
		options, err := database.GetOptions(state.Db, sc)
		if err != nil {
			return fmt.Errorf("error getting options: %w", err)
		}
		if options.Deliberation {
			return httpError(http.StatusBadRequest, "cannot score due to deliberation mode being enabled")
		}

		// If the project isn't in the judge's seen projects, return an error
		index := util.FindSeenProjectIndex(judge, projectId)
		if index == -1 {
			return httpError(http.StatusBadRequest, "judge hasn't seen project or project is invalid")
		}

		// Update the judge's object for the project
		err = database.UpdateJudgeStars(state.Db, sc, judge.Id, index, starReq.Starred)
		if err != nil {
			return fmt.Errorf("error updating judge starred in database: %w", err)
		}

		return nil
	})
	if err != nil {
		respondWithError(ctx, http.StatusInternalServerError, "", err)
		return
	}

	// Send OK
	starred := "Removed"
	if starReq.Starred {
		starred = "Added"
	}
	state.Logger.JudgeLogf(judge, "%s star for project %s", starred, rawProjectId)
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

type UpdateNotesRequest struct {
	Notes string `json:"notes"`
}

// maxNotesLength caps a judge's personal notes for one project.
const maxNotesLength = 2000

// PUT /judge/notes/:id - Update the notes of a judge
func JudgeUpdateNotes(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the judge from the context
	judge := ctx.MustGet("judge").(*models.Judge)

	// Get the project ID from the URL
	rawProjectId := ctx.Param("id")
	projectId, err := primitive.ObjectIDFromHex(rawProjectId)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid project ID"})
		return
	}

	// Get the request object
	var notesReq UpdateNotesRequest
	err = ctx.BindJSON(&notesReq)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading request body: " + err.Error()})
		return
	}
	if len(notesReq.Notes) > maxNotesLength {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("notes must be at most %d characters", maxNotesLength)})
		return
	}

	// Update only this project's notes, so a concurrent finish cannot be
	// overwritten by a full seen_projects write.
	err = database.WithTransaction(state.Db, func(sc mongo.SessionContext) error {
		options, err := database.GetOptions(state.Db, sc)
		if err != nil {
			return fmt.Errorf("error getting options: %w", err)
		}
		if options.Deliberation {
			return httpError(http.StatusBadRequest, "cannot score due to deliberation mode being enabled")
		}

		matched, err := database.UpdateJudgeNotesByProject(state.Db, sc, judge.Id, projectId, notesReq.Notes)
		if err != nil {
			return fmt.Errorf("error updating judge notes in database: %w", err)
		}
		if !matched {
			return httpError(http.StatusBadRequest, "judge hasn't seen project or project is invalid")
		}

		return nil
	})
	if err != nil {
		respondWithError(ctx, http.StatusInternalServerError, "", err)
		return
	}

	// Send OK
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

// POST /judge/reassign - Reassigns judge numbers to all judges that are not in a track
func ReassignJudgeGroups(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Run the remaining actions in a transaction
	err := database.WithTransaction(state.Db, func(sc mongo.SessionContext) error {
		// Get options from database
		options, err := database.GetOptions(state.Db, sc)
		if err != nil {
			return fmt.Errorf("error getting options: %w", err)
		}

		// Don't do if not enabled
		if !options.MultiGroup {
			return httpError(http.StatusBadRequest, "multi-group not enabled")
		}

		// Reassign judge groups
		err = database.PutJudgesInGroups(state.Db)
		if err != nil {
			return fmt.Errorf("error reassigning judge groups: %w", err)
		}
		return nil
	})
	if err != nil {
		respondWithError(ctx, http.StatusInternalServerError, "", err)
		return
	}

	// Send OK
	state.Logger.AdminLogf("Reassigned judge groups")
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

// PUT /judge/move/:id - Move a judge to a different group
func MoveJudge(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the ID from the URL
	id := ctx.Param("id")

	// Get the request object
	var moveReq util.MoveGroupRequest
	err := ctx.BindJSON(&moveReq)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading request body: " + err.Error()})
		return
	}

	// Convert ID string to ObjectID
	judgeObjectId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid judge ID"})
		return
	}

	// Move the judge to the new group
	err = database.SetJudgeGroup(state.Db, ctx, &judgeObjectId, moveReq.Group)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error moving judge group: " + err.Error()})
		return
	}

	// Send OK
	state.Logger.AdminLogf("Moved judge %s to group %d", id, moveReq.Group)
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

// POST /judge/move - Move selected judges to a different group
func MoveSelectedJudges(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the request object
	var moveReq util.MoveSelectedRequest
	err := ctx.BindJSON(&moveReq)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading request body: " + err.Error()})
		return
	}

	// Move the judges to the new group
	err = database.SetJudgesGroup(state.Db, ctx, moveReq.Items, moveReq.Group)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error moving judges group: " + err.Error()})
		return
	}

	// Send OK
	state.Logger.AdminLogf("Moved %d judges to group %d", len(moveReq.Items), moveReq.Group)
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

type AddJudgeFromQRRequest struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Track  string `json:"track"`
	NoSend *bool  `json:"no_send"`
}

// POST /judge/qr/add - Add a judge from a QR code
func AddJudgeFromQR(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the request object
	var qrReq AddJudgeFromQRRequest
	err := ctx.BindJSON(&qrReq)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "error reading request body: " + err.Error()})
		return
	}

	// Basic validation before opening a transaction
	if qrReq.Name == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	if qrReq.Email == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "email is required"})
		return
	}
	if !funcs.CheckEmail(qrReq.Email) {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Please enter a valid email address"})
		return
	}

	// Get hostname from request for sending emails
	hostname := util.GetFullHostname(ctx)

	var judge *models.Judge
	var track string

	// Run the remaining actions in a transaction
	err = database.WithTransaction(state.Db, func(sc mongo.SessionContext) error {
		// Get the options from the database
		options, err := database.GetOptions(state.Db, sc)
		if err != nil {
			return fmt.Errorf("error getting options: %w", err)
		}

		// Make sure the code is correct and reject empty code
		expectedCode := options.QRCode
		if qrReq.Track != "" {
			expectedCode = options.TrackQRCodes[qrReq.Track]
		}
		if qrReq.Code == "" || expectedCode == "" || qrReq.Code != expectedCode {
			return httpError(http.StatusBadRequest, "invalid QR code")
		}

		// Check if the judge already exists (by email)
		existing, err := database.FindJudgeByEmail(state.Db, sc, qrReq.Email)
		if err != nil {
			return fmt.Errorf("error finding judge in database: %w", err)
		}
		if existing != nil {
			return httpError(http.StatusBadRequest, "judge already exists")
		}

		// Determine group judge should go in
		group := int64(0)
		if qrReq.Track == "" {
			group, err = database.GetMinJudgeGroup(state.Db, sc)
			if err != nil {
				return fmt.Errorf("error getting judge group: %w", err)
			}
		}

		// Create the judge
		judge, err = models.NewJudge(qrReq.Name, qrReq.Email, qrReq.Track, "", group)
		if err != nil {
			return fmt.Errorf("error generating judge code: %w", err)
		}
		track = judge.Track

		// Insert the judge into the database
		err = database.InsertJudge(state.Db, sc, judge)
		if err != nil {
			return fmt.Errorf("error inserting judge into database: %w", err)
		}

		return nil
	})
	if err != nil {
		respondWithError(ctx, http.StatusInternalServerError, "", err)
		return
	}

	// Send email after commit (avoid side effects inside retryable tx)
	if qrReq.NoSend == nil || !*qrReq.NoSend {
		if err := funcs.SendJudgeEmail(judge, hostname); err != nil {
			state.Logger.AdminLogf("Added judge %s (%s) from QR code but failed to send email: %s", judge.Name, judge.Email, err.Error())
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": "judge created but error sending judge email: " + err.Error()})
			return
		}
	}

	// Send OK
	trackLabel := ""
	if track != "" {
		trackLabel = ", track " + track
	}
	state.Logger.AdminLogf("Added judge %s (%s) from QR code%s", judge.Name, judge.Email, trackLabel)
	ctx.JSON(http.StatusOK, gin.H{"ok": 1})
}

// GET /judge/deliberation - Get the status of the deliberation
func GetDeliberationStatus(ctx *gin.Context) {
	// Get the state from the context
	state := GetState(ctx)

	// Get the options from the database
	options, err := database.GetOptions(state.Db, ctx)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error getting options: " + err.Error()})
		return
	}

	if options.Deliberation {
		ctx.JSON(http.StatusOK, gin.H{"ok": 1})
	} else {
		ctx.JSON(http.StatusOK, gin.H{"ok": 0})
	}
}
