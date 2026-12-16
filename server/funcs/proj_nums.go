package funcs

import (
	"fmt"
	"server/database"
	"server/models"
	"sort"

	"go.mongodb.org/mongo-driver/mongo"
)

// ReassignNums assigns project numbers in order.
func ReassignNums(db *mongo.Database) error {
	err := database.WithTransaction(db, func(sc mongo.SessionContext) error {
		// Get all the projects from the database
		projects, err := database.FindAllProjects(db, sc)
		if err != nil {
			return fmt.Errorf("error getting projects from database: %w", err)
		}

		// If projects is empty, send OK
		if len(projects) == 0 {
			return nil
		}

		// Sort projets by table num
		sort.Sort(models.ByTableNumber(projects))

		// Set init table num to 0
		tableNum := int64(0)

		// Loop through all projects
		for _, project := range projects {
			tableNum++
			project.Location = tableNum
		}

		// Update all projects in the database
		err = database.UpdateProjects(db, sc, projects)
		if err != nil {
			return fmt.Errorf("error updating projects in database: %w", err)
		}
		return nil
	})

	return err
}

// IncrementJudgeGroupNum increments every single judges' group number.
func IncrementJudgeGroupNum(db *mongo.Database) error {
	return database.WithTransaction(db, func(sc mongo.SessionContext) error {
		// Get the options from the database
		options, err := database.GetOptions(db, sc)
		if err != nil {
			return fmt.Errorf("error getting options from database: %w", err)
		}

		// Get the judges from the database
		judges, err := database.FindAllJudges(db, sc)
		if err != nil {
			return fmt.Errorf("error getting judges from database: %w", err)
		}

		// Increment the group number for each judge
		if options.NumGroups <= 0 {
			return fmt.Errorf("invalid number of groups: %d", options.NumGroups)
		}
		for _, judge := range judges {
			judge.Group = (judge.Group + 1) % options.NumGroups
		}

		// Update all judges in the database
		err = database.UpdateJudgeGroups(db, sc, judges)
		if err != nil {
			return fmt.Errorf("error updating judges in database: %w", err)
		}

		// Increment the manual switch count in the database
		err = database.IncrementManualSwitches(db, sc)
		if err != nil {
			return fmt.Errorf("error incrementing manual switches in database: %w", err)
		}

		return nil
	})
}
