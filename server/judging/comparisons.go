package judging

import (
	"context"
	"errors"
	"server/database"
	"server/models"
	"sync"

	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type Comparisons struct {
	Arr      [][]int                    `json:"arr"`
	IdNumMap map[primitive.ObjectID]int `json:"id_num_map"`
	Mutex    sync.Mutex                 `json:"mutex"`
}

// CreateComparisons will create the comparisons array from a list of
// judges and projects
func CreateComparisons(projects []*models.Project, judges []*models.Judge) *Comparisons {
	// Create comps object
	comps := Comparisons{
		Arr:      make([][]int, len(projects)),
		IdNumMap: make(map[primitive.ObjectID]int),
		Mutex:    sync.Mutex{},
	}

	// Fill array
	for i := range comps.Arr {
		comps.Arr[i] = make([]int, len(projects))
	}

	// Loop through projects and create the map
	for i, p := range projects {
		comps.IdNumMap[p.Id] = i
	}

	// For each judge, add their comparisons
	for _, j := range judges {
		// Loop through list of judged projects and add each comparison to the matrix
		for i, ap := range j.SeenProjects {
			aid, ok := comps.IdNumMap[ap.ProjectId]
			// The project may have been deleted, so skip unknown IDs
			// instead of letting them fall through to index 0
			if !ok {
				continue
			}

			for _, bp := range j.SeenProjects[i+1:] {
				bid, ok := comps.IdNumMap[bp.ProjectId]
				if !ok {
					continue
				}
				comps.Arr[aid][bid]++
				comps.Arr[bid][aid]++
			}
		}
	}

	return &comps
}

func LoadComparisons(db *mongo.Database) (*Comparisons, error) {
	comps_any, err := database.WithTransactionItem(db, func(sc mongo.SessionContext) (any, error) {
		comps, err := LoadComparisonsWithTx(db, sc)
		if err != nil {
			return nil, err
		}

		return comps, nil
	})
	if err != nil {
		return nil, err
	}

	comps, ok := comps_any.(*Comparisons)
	if !ok {
		return nil, errors.New("load comparisons did not return a comparisons object")
	}
	return comps, nil
}

// LoadComparisonsWithTx will create the comparisons from the database
func LoadComparisonsWithTx(db *mongo.Database, ctx context.Context) (*Comparisons, error) {
	// Get all judges
	judges, err := database.FindAllJudges(db, ctx)
	if err != nil {
		return nil, err
	}

	// Get all project
	projects, err := database.FindAllProjects(db, ctx)
	if err != nil {
		return nil, err
	}

	return CreateComparisons(projects, judges), nil
}

// Once a judge has judged a project, add all pairs of that project to
// the projects that the judge has judged to the array
func (c *Comparisons) UpdateProjectComparisonCount(prevSeen []models.JudgedProject, newProj primitive.ObjectID) {
	c.Mutex.Lock()
	defer c.Mutex.Unlock()

	// Increment the indices of the current project + all prev projects
	newProjId, ok := c.IdNumMap[newProj]
	if !ok {
		return
	}
	for _, v := range prevSeen {
		vId, ok := c.IdNumMap[v.ProjectId]
		if !ok {
			continue
		}
		c.Arr[vId][newProjId]++
		c.Arr[newProjId][vId]++
	}
}

// FindLeastCompared finds the project that has been compared the LEAST
// to all other projects. Projects param MUST not be empty.
func (c *Comparisons) FindLeastCompared(projects []*models.Project, prevSeen []models.JudgedProject) *models.Project {
	c.Mutex.Lock()
	defer c.Mutex.Unlock()

	if len(projects) == 0 {
		return nil
	}

	minProj := projects[0]
	min := 0x7FFFFFFF
	// Loop through all potential projects and find the one with the most seen
	for _, v := range projects {
		curr := 0
		vId, ok := c.IdNumMap[v.Id]
		if !ok {
			continue
		}
		for _, p := range prevSeen {
			pId, ok := c.IdNumMap[p.ProjectId]
			if !ok {
				continue
			}
			curr += c.Arr[vId][pId]
		}
		if curr < min {
			min = curr
			minProj = v
		}
	}

	return minProj
}

// Replace swaps the comparison matrix and ID map under the lock.
func (c *Comparisons) Replace(other *Comparisons) {
	c.Mutex.Lock()
	defer c.Mutex.Unlock()

	c.Arr = other.Arr
	c.IdNumMap = other.IdNumMap
}

// ReloadComparisons will reload the comparisons from the database.
// The new matrix is built before the lock is taken so readers never see a
// partially swapped matrix.
func ReloadComparisons(db *mongo.Database, ctx context.Context, comparisons *Comparisons) error {
	newComps, err := LoadComparisonsWithTx(db, ctx)
	if err != nil {
		return err
	}

	comparisons.Replace(newComps)

	return nil
}
