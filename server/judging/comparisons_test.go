package judging

import (
	"testing"

	"server/models"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func testProject(name string) *models.Project {
	return &models.Project{Id: primitive.NewObjectID(), Name: name}
}

// TestCreateComparisonsSkipsUnknownProjects verifies that a seen_projects entry
// for a project that no longer exists does not fall through to index 0 and
// corrupt another project's comparison counts (B5).
func TestCreateComparisonsSkipsUnknownProjects(t *testing.T) {
	p1 := testProject("one")
	p2 := testProject("two")
	deletedID := primitive.NewObjectID()

	judge := &models.Judge{
		SeenProjects: []models.JudgedProject{
			{ProjectId: p1.Id},
			{ProjectId: deletedID},
			{ProjectId: p2.Id},
		},
	}

	comps := CreateComparisons([]*models.Project{p1, p2}, []*models.Judge{judge})

	a, ok := comps.IdNumMap[p1.Id]
	if !ok {
		t.Fatal("project one is missing from IdNumMap")
	}
	b, ok := comps.IdNumMap[p2.Id]
	if !ok {
		t.Fatal("project two is missing from IdNumMap")
	}

	if comps.Arr[a][b] != 1 || comps.Arr[b][a] != 1 {
		t.Fatalf("p1/p2 comparison count should be 1/1, got %d/%d", comps.Arr[a][b], comps.Arr[b][a])
	}
	if comps.Arr[a][a] != 0 || comps.Arr[b][b] != 0 {
		t.Fatalf("a deleted project must not be counted against itself, got diagonal %d/%d", comps.Arr[a][a], comps.Arr[b][b])
	}
}

// TestUpdateProjectComparisonCount verifies that finishing a project increments
// its comparison count against every previously seen project (B1).
func TestUpdateProjectComparisonCount(t *testing.T) {
	p1 := testProject("one")
	p2 := testProject("two")
	p3 := testProject("three")

	comps := CreateComparisons([]*models.Project{p1, p2, p3}, nil)
	prevSeen := []models.JudgedProject{{ProjectId: p1.Id}, {ProjectId: p2.Id}}

	comps.UpdateProjectComparisonCount(prevSeen, p3.Id)

	newID := comps.IdNumMap[p3.Id]
	for _, prev := range prevSeen {
		prevID := comps.IdNumMap[prev.ProjectId]
		if comps.Arr[newID][prevID] != 1 || comps.Arr[prevID][newID] != 1 {
			t.Fatalf("new project should have one comparison with %s, got %d/%d", prev.ProjectId.Hex(), comps.Arr[newID][prevID], comps.Arr[prevID][newID])
		}
	}
	if comps.Arr[newID][newID] != 0 {
		t.Fatal("a project must not be compared with itself")
	}
}

// TestUpdateProjectComparisonCountSkipsUnknownIDs verifies that deleted or
// not-yet-loaded projects do not panic or fall through to index 0.
func TestUpdateProjectComparisonCountSkipsUnknownIDs(t *testing.T) {
	p1 := testProject("one")
	p2 := testProject("two")
	comps := CreateComparisons([]*models.Project{p1, p2}, nil)

	// An unknown new project is a no-op.
	comps.UpdateProjectComparisonCount([]models.JudgedProject{{ProjectId: p1.Id}}, primitive.NewObjectID())

	// Unknown previous projects are skipped while known ones still count.
	comps.UpdateProjectComparisonCount([]models.JudgedProject{
		{ProjectId: primitive.NewObjectID()},
		{ProjectId: p1.Id},
	}, p2.Id)

	a := comps.IdNumMap[p1.Id]
	b := comps.IdNumMap[p2.Id]
	if comps.Arr[a][b] != 1 || comps.Arr[b][a] != 1 {
		t.Fatalf("known pair should be counted exactly once, got %d/%d", comps.Arr[a][b], comps.Arr[b][a])
	}
	if comps.Arr[a][a] != 0 || comps.Arr[b][b] != 0 {
		t.Fatalf("unknown IDs must not corrupt index 0, got diagonal %d/%d", comps.Arr[a][a], comps.Arr[b][b])
	}
}

// TestFindLeastComparedSkipsUnknownProjects verifies that an unknown ID in the
// judge's history does not make the lookup panic or skew the result.
func TestFindLeastComparedSkipsUnknownProjects(t *testing.T) {
	p1 := testProject("one")
	p2 := testProject("two")

	comps := CreateComparisons([]*models.Project{p1, p2}, nil)
	comps.UpdateProjectComparisonCount([]models.JudgedProject{{ProjectId: p1.Id}}, p2.Id)

	// p1 has no comparisons, p2 has one with p1, so p1 is the least compared.
	got := comps.FindLeastCompared([]*models.Project{p1, p2}, []models.JudgedProject{
		{ProjectId: primitive.NewObjectID()},
		{ProjectId: p1.Id},
	})
	if got == nil || got.Id != p1.Id {
		t.Fatalf("expected the least compared project to be %s, got %v", p1.Id.Hex(), got)
	}
}
