package funcs

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"server/models"
	"server/util"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/exp/slices"
)

const utf8BOM = "\xef\xbb\xbf"

// CSVParseError marks an error caused by invalid CSV content, as opposed to a
// database or internal error, so handlers can respond with 400.
type CSVParseError struct {
	Err error
}

func (e *CSVParseError) Error() string { return e.Err.Error() }
func (e *CSVParseError) Unwrap() error { return e.Err }

func csvParseErrorf(format string, args ...any) error {
	return &CSVParseError{Err: fmt.Errorf(format, args...)}
}

func wrapCSVParseError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := err.(*CSVParseError); ok {
		return err
	}
	return &CSVParseError{Err: err}
}

// newCSVReader strips a leading UTF-8 BOM and returns a reader that allows
// rows with differing column counts (optional trailing columns).
func newCSVReader(content string) (*csv.Reader, string) {
	content = strings.TrimPrefix(content, utf8BOM)
	r := csv.NewReader(strings.NewReader(content))
	r.FieldsPerRecord = -1
	return r, content
}

func skipCSVHeader(r *csv.Reader) error {
	_, err := r.Read()
	if err == io.EOF {
		return nil
	}
	if err != nil {
		return wrapCSVParseError(fmt.Errorf("error reading CSV header: %w", err))
	}
	return nil
}

func trimRecord(record []string) {
	for i := range record {
		record[i] = strings.TrimSpace(record[i])
	}
}

func splitChallengeList(raw string) []string {
	challengeList := []string{}
	if strings.TrimSpace(raw) == "" {
		return challengeList
	}
	for _, challenge := range strings.Split(raw, ",") {
		challenge = strings.TrimSpace(challenge)
		if challenge != "" {
			challengeList = append(challengeList, challenge)
		}
	}
	return challengeList
}

func ignoredChallenge(challengeList []string, ignoreTracks []string) bool {
	for _, ignoreTrack := range ignoreTracks {
		if slices.Contains(challengeList, ignoreTrack) {
			return true
		}
	}
	return false
}

// Read CSV file and return a slice of judge structs
func ParseJudgeCSV(content string, hasHeader bool) ([]*models.Judge, error) {
	r, content := newCSVReader(content)

	// Empty CSV file
	if content == "" {
		return []*models.Judge{}, nil
	}

	// If the CSV file has a header, skip the first line
	if hasHeader {
		if err := skipCSVHeader(r); err != nil {
			return nil, err
		}
	}

	// Read the CSV file, looping through each record
	judges := []*models.Judge{}
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, wrapCSVParseError(err)
		}

		// Make sure the record has 2+ elements (name, email, tracks [optional], notes [optional])
		if len(record) < 2 {
			return nil, csvParseErrorf("record does not contain 2-3 (name, email, tracks [optional] notes [optional]) elements: '%s'", strings.Join(record, ","))
		}

		trimRecord(record)
		name := record[0]
		email := record[1]
		if name == "" {
			return nil, csvParseErrorf("judge record is missing a name: '%s'", strings.Join(record, ","))
		}
		if email == "" {
			return nil, csvParseErrorf("judge record is missing an email: '%s'", strings.Join(record, ","))
		}

		// Assign notes and tracks
		track := ""
		notes := ""
		if len(record) >= 3 {
			track = record[2]
		}
		if len(record) >= 4 {
			notes = record[3]
		}

		// Add judge to slice
		judge, err := models.NewJudge(name, email, track, notes, -1)
		if err != nil {
			return nil, wrapCSVParseError(fmt.Errorf("error generating judge code: %w", err))
		}
		judges = append(judges, judge)
	}

	return judges, nil
}

// Read CSV file and return a slice of project structs. Table numbers start at
// startTableNum + 1 for the first non-ignored project.
func ParseProjectCsv(content string, hasHeader bool, startTableNum int64, options *models.Options) ([]*models.Project, error) {
	r, content := newCSVReader(content)

	// Empty CSV file
	if content == "" {
		return []*models.Project{}, nil
	}

	if options == nil {
		options = models.NewOptions()
	}

	// If the CSV file has a header, skip the first line
	if hasHeader {
		if err := skipCSVHeader(r); err != nil {
			return nil, err
		}
	}

	// Read the CSV file, looping through each record
	tableNum := startTableNum
	projects := []*models.Project{}
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, wrapCSVParseError(err)
		}

		// Make sure the record has at least 3 elements (name, description, URL)
		if len(record) < 3 {
			return nil, csvParseErrorf("record contains less than 3 elements: '%s'", strings.Join(record, ","))
		}

		trimRecord(record)

		// Get the challenge list
		challengeList := []string{}
		if len(record) > 5 {
			challengeList = splitChallengeList(record[5])
		}

		// If the challenge list contains the ignore track, skip the project
		if ignoredChallenge(challengeList, options.IgnoreTracks) {
			continue
		}

		// Optional fields
		tryLink := ""
		if len(record) > 3 {
			tryLink = record[3]
		}
		videoLink := ""
		if len(record) > 4 {
			videoLink = record[4]
		}

		name := record[0]
		description := record[1]
		url := record[2]
		if name == "" {
			return nil, csvParseErrorf("project record is missing a name: '%s'", strings.Join(record, ","))
		}
		if description == "" {
			return nil, csvParseErrorf("project record is missing a description: '%s'", strings.Join(record, ","))
		}
		if url == "" {
			return nil, csvParseErrorf("project record is missing a url: '%s'", strings.Join(record, ","))
		}

		if !util.IsValidHTTPURL(url) {
			return nil, csvParseErrorf("invalid project url: %s", url)
		}
		if tryLink != "" && !util.IsValidHTTPURL(tryLink) {
			return nil, csvParseErrorf("invalid try link url: %s", tryLink)
		}
		if videoLink != "" && !util.IsValidHTTPURL(videoLink) {
			return nil, csvParseErrorf("invalid video link url: %s", videoLink)
		}

		// Increment the table number
		tableNum++

		// Add project to slice
		projects = append(projects, models.NewProject(name, tableNum, util.GroupFromTable(options, tableNum), description, url, tryLink, videoLink, challengeList))
	}

	return projects, nil
}

// TODO: After event, devpost will add a column between 0 and 1, the "auto assigned table numbers" TT - idk what to do abt this
// Generate a workable CSV for Jury based on the output CSV from Devpost
// Columns:
//  0. Project Title - title
//  1. Submission Url - url
//  2. Project Status - Draft or Submitted (ignore drafts)
//  3. Judging Status - ignore
//  4. Highest Step Completed - ignore
//  5. Project Created At - ignore
//  6. About The Project - description
//  7. "Try it out" Links" - try_link
//  8. Video Demo Link - video_link
//  9. Opt-In Prizes - challenge_list
//  10. Built With - ignore
//  11. Notes - ignore
//  12. Team Colleges/Universities - ignore
//  13. Additional Team Member Count - ignore
//  14. (and remiaining rows) Custom questions - custom_questions (ignore for now)
func ParseDevpostCSV(content string, startTableNum int64, options *models.Options) ([]*models.Project, error) {
	r, content := newCSVReader(content)

	// Empty CSV file
	if content == "" {
		return []*models.Project{}, nil
	}

	if options == nil {
		options = models.NewOptions()
	}

	// Skip the first line
	if err := skipCSVHeader(r); err != nil {
		return nil, err
	}

	// Read the CSV file, looping through each record
	tableNum := startTableNum
	projects := []*models.Project{}
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, wrapCSVParseError(err)
		}

		// Make sure the record has 14 or more elements (see above)
		if len(record) < 13 {
			return nil, csvParseErrorf("record does not contain 14 or more elements (invalid devpost csv): '%s'", strings.Join(record, ","))
		}

		trimRecord(record)

		// If the project is a Draft, skip it
		if record[2] == "Draft" {
			continue
		}

		// Split challenge list into a slice and trim them
		challengeList := splitChallengeList(record[9])

		// If the challenge list contains the ignore track, skip the project
		if ignoredChallenge(challengeList, options.IgnoreTracks) {
			continue
		}

		name := record[0]
		url := record[1]
		description := record[6]
		if name == "" {
			return nil, csvParseErrorf("devpost record is missing a project title: '%s'", strings.Join(record, ","))
		}
		if url == "" {
			return nil, csvParseErrorf("devpost record is missing a submission url: '%s'", strings.Join(record, ","))
		}
		if description == "" {
			return nil, csvParseErrorf("devpost record is missing a description: '%s'", strings.Join(record, ","))
		}

		if !util.IsValidHTTPURL(url) {
			return nil, csvParseErrorf("invalid project url: %s", url)
		}
		if record[7] != "" && !util.IsValidHTTPURL(record[7]) {
			return nil, csvParseErrorf("invalid try link url: %s", record[7])
		}
		if record[8] != "" && !util.IsValidHTTPURL(record[8]) {
			return nil, csvParseErrorf("invalid video link url: %s", record[8])
		}

		// Increment the table number
		tableNum++

		// Add project to slice
		projects = append(projects, models.NewProject(
			name,
			tableNum,
			util.GroupFromTable(options, tableNum),
			description,
			url,
			record[7],
			record[8],
			challengeList,
		))
	}

	return projects, nil
}

// DuplicateJudgeWarnings returns human-readable warnings for imported judges
// whose name or email matches an existing judge or another imported judge.
func DuplicateJudgeWarnings(existing []*models.Judge, incoming []*models.Judge) []string {
	warnings := []string{}
	seenNames := map[string]bool{}
	seenEmails := map[string]bool{}
	for _, judge := range existing {
		if name := strings.ToLower(strings.TrimSpace(judge.Name)); name != "" {
			seenNames[name] = true
		}
		if email := strings.ToLower(strings.TrimSpace(judge.Email)); email != "" {
			seenEmails[email] = true
		}
	}
	reportedNames := map[string]bool{}
	reportedEmails := map[string]bool{}
	for _, judge := range incoming {
		name := strings.ToLower(strings.TrimSpace(judge.Name))
		email := strings.ToLower(strings.TrimSpace(judge.Email))
		if name != "" && seenNames[name] && !reportedNames[name] {
			warnings = append(warnings, fmt.Sprintf("duplicate judge name: %s", judge.Name))
			reportedNames[name] = true
		}
		if email != "" && seenEmails[email] && !reportedEmails[email] {
			warnings = append(warnings, fmt.Sprintf("duplicate judge email: %s", judge.Email))
			reportedEmails[email] = true
		}
		if name != "" {
			seenNames[name] = true
		}
		if email != "" {
			seenEmails[email] = true
		}
	}
	return warnings
}

// DuplicateProjectWarnings returns human-readable warnings for imported
// projects whose name or URL matches an existing project or another imported
// project.
func DuplicateProjectWarnings(existing []*models.Project, incoming []*models.Project) []string {
	warnings := []string{}
	seenNames := map[string]bool{}
	seenUrls := map[string]bool{}
	for _, project := range existing {
		if name := strings.ToLower(strings.TrimSpace(project.Name)); name != "" {
			seenNames[name] = true
		}
		if url := strings.ToLower(strings.TrimSpace(project.Url)); url != "" {
			seenUrls[url] = true
		}
	}
	reportedNames := map[string]bool{}
	reportedUrls := map[string]bool{}
	for _, project := range incoming {
		name := strings.ToLower(strings.TrimSpace(project.Name))
		url := strings.ToLower(strings.TrimSpace(project.Url))
		if name != "" && seenNames[name] && !reportedNames[name] {
			warnings = append(warnings, fmt.Sprintf("duplicate project name: %s", project.Name))
			reportedNames[name] = true
		}
		if url != "" && seenUrls[url] && !reportedUrls[url] {
			warnings = append(warnings, fmt.Sprintf("duplicate project url: %s", project.Url))
			reportedUrls[url] = true
		}
		if name != "" {
			seenNames[name] = true
		}
		if url != "" {
			seenUrls[url] = true
		}
	}
	return warnings
}

// AddCSVData adds a CSV file to the response
func AddCsvData(name string, content []byte, ctx *gin.Context) {
	ctx.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s.csv", name))
	ctx.Header("Content-Type", "text/csv")
	ctx.Data(http.StatusOK, "text/csv", content)
}

// AddZipFile adds a zip file to the response
func AddZipFile(name string, content []byte, ctx *gin.Context) {
	ctx.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s.zip", name))
	ctx.Header("Content-Type", "application/octet-stream")
	ctx.Data(http.StatusOK, "application/octet-stream", content)
}

// Create a CSV file from a list of judges
func CreateJudgeCSV(judges []*models.Judge) []byte {
	csvBuffer := &bytes.Buffer{}

	// Create a new CSV writer
	w := csv.NewWriter(csvBuffer)

	// Write the header
	// TODO: Add judge rankings to output
	w.Write([]string{"Name", "Email", "Notes", "Code", "Active", "ReadWelcome", "Seen", "LastActivity"})

	// Write each judge
	for _, judge := range judges {
		w.Write([]string{judge.Name, judge.Email, judge.Notes, judge.Code, fmt.Sprintf("%t", judge.Active), fmt.Sprintf("%t", judge.ReadWelcome), fmt.Sprintf("%d", judge.Seen), fmt.Sprintf("%d", judge.LastActivity)})
	}

	// Flush the writer
	w.Flush()

	return csvBuffer.Bytes()
}

// Create a CSV file from the judges but only the rankings
func CreateJudgeRankingCSV(judges []*models.Judge) []byte {
	csvBuffer := &bytes.Buffer{}

	// Create a new CSV writer
	w := csv.NewWriter(csvBuffer)

	// Write the header
	w.Write([]string{"Name", "Code", "Ranked", "Unranked"})

	// Write each judge
	for _, judge := range judges {
		// Don't include if their rankings are empty :/
		if len(judge.Rankings) == 0 {
			continue
		}

		// Create a list of all ranked projects (just their location)
		ranked := make([]int64, 0, len(judge.Rankings))
		for _, projId := range judge.Rankings {
			idx := util.IndexFunc(judge.SeenProjects, func(p models.JudgedProject) bool {
				return p.ProjectId == projId
			})
			if idx == -1 {
				continue
			}

			ranked = append(ranked, judge.SeenProjects[idx].Location)
		}

		// Create a list of all unranked projects (filter using ranked projects)
		unranked := make([]int64, 0, len(judge.SeenProjects))
		for _, proj := range judge.SeenProjects {
			if !util.ContainsFunc(ranked, func(table int64) bool { return table == proj.Location }) {
				unranked = append(unranked, proj.Location)
			}
		}

		// Convert arrays to strings
		rankedStr := util.IntToString(ranked)
		unrankedStr := util.IntToString(unranked)

		// Write line to CSV
		w.Write([]string{judge.Name, judge.Code, strings.Join(rankedStr, ","), strings.Join(unrankedStr, ",")})
	}

	// Flush the writer
	w.Flush()

	return csvBuffer.Bytes()
}

// Create a CSV file from a list of projects
func CreateProjectCSV(projects []*models.Project) []byte {
	csvBuffer := &bytes.Buffer{}

	// Create a new CSV writer
	w := csv.NewWriter(csvBuffer)

	// Write the header
	w.Write([]string{"Name", "Table", "Description", "URL", "TryLink", "VideoLink", "ChallengeList", "Seen", "Active", "LastActivity"})

	// Write each project
	for _, project := range projects {
		w.Write([]string{project.Name, fmt.Sprintf("Table %d", project.Location), project.Description, project.Url, project.TryLink, project.VideoLink, strings.Join(project.ChallengeList, ","), fmt.Sprintf("%d", project.Seen), fmt.Sprintf("%t", project.Active), fmt.Sprintf("%d", project.LastActivity)})
	}

	// Flush the writer
	w.Flush()

	return csvBuffer.Bytes()
}

// CreateProjectChallengeZip creates a zip file with a CSV for each challenge
func CreateProjectChallengeZip(projects []*models.Project) ([]byte, error) {
	csvList := [][]byte{}

	// Get list of challenges
	challengeList := []string{}
	for _, project := range projects {
		for _, challenge := range project.ChallengeList {
			if !contains(challengeList, challenge) {
				challengeList = append(challengeList, challenge)
			}
		}
	}

	// Create a CSV for each challenge
	for _, challenge := range challengeList {
		currChallengeProjects := []*models.Project{}
		for _, project := range projects {
			if contains(project.ChallengeList, challenge) {
				currChallengeProjects = append(currChallengeProjects, project)
			}
		}

		// Create CSV for the challenge
		csv := CreateProjectCSV(currChallengeProjects)
		csvList = append(csvList, csv)
	}

	// Create buffer for zip file
	zipBuffer := &bytes.Buffer{}

	// Create a new zip writer
	w := zip.NewWriter(zipBuffer)

	// Write each CSV to the zip file
	for i, csv := range csvList {
		f, err := w.Create(fmt.Sprintf("%s.csv", challengeList[i]))
		if err != nil {
			return nil, err
		}

		_, err = f.Write(csv)
		if err != nil {
			return nil, err
		}
	}

	// Close the zip writer
	err := w.Close()
	if err != nil {
		return nil, err
	}

	return zipBuffer.Bytes(), nil
}

// contains checks if a string is in a list of strings
func contains(list []string, str string) bool {
	for _, s := range list {
		if s == str {
			return true
		}
	}
	return false
}
