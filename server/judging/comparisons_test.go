package judging

import (
	"sync"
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

func TestCreateComparisonsEmptyAndUnknownProjects(t *testing.T) {
	comps := CreateComparisons([]*models.Project{}, nil)
	if comps.Arr == nil || len(comps.Arr) != 0 {
		t.Fatalf("expected non-nil empty Arr, got %#v", comps.Arr)
	}
	if comps.IdNumMap == nil || len(comps.IdNumMap) != 0 {
		t.Fatalf("expected non-nil empty IdNumMap, got %#v", comps.IdNumMap)
	}

	// Judges may still reference deleted projects when there are zero projects.
	comps = CreateComparisons(nil, []*models.Judge{{
		SeenProjects: []models.JudgedProject{{ProjectId: primitive.NewObjectID()}},
	}})
	if len(comps.Arr) != 0 || len(comps.IdNumMap) != 0 {
		t.Fatalf("expected empty comparisons, got Arr=%d map=%d", len(comps.Arr), len(comps.IdNumMap))
	}
}

func TestCreateComparisonsCountsAndSymmetry(t *testing.T) {
	p1 := testProject("one")
	p2 := testProject("two")
	p3 := testProject("three")
	projects := []*models.Project{p1, p2, p3}

	judge1 := &models.Judge{SeenProjects: []models.JudgedProject{
		{ProjectId: p1.Id},
		{ProjectId: p2.Id},
		{ProjectId: p3.Id},
	}}
	comps := CreateComparisons(projects, []*models.Judge{judge1})

	for i := range projects {
		if len(comps.Arr[i]) != len(projects) {
			t.Fatalf("row %d has length %d, want %d", i, len(comps.Arr[i]), len(projects))
		}
		for j := range projects {
			if i == j {
				if comps.Arr[i][j] != 0 {
					t.Fatalf("diagonal [%d][%d] = %d, want 0", i, j, comps.Arr[i][j])
				}
				continue
			}
			if comps.Arr[i][j] != 1 {
				t.Fatalf("Arr[%d][%d] = %d, want 1", i, j, comps.Arr[i][j])
			}
			if comps.Arr[i][j] != comps.Arr[j][i] {
				t.Fatalf("matrix not symmetric at [%d][%d]", i, j)
			}
		}
	}

	judge2 := &models.Judge{SeenProjects: []models.JudgedProject{
		{ProjectId: p1.Id},
		{ProjectId: p2.Id},
	}}
	comps = CreateComparisons(projects, []*models.Judge{judge1, judge2})
	a := comps.IdNumMap[p1.Id]
	b := comps.IdNumMap[p2.Id]
	c := comps.IdNumMap[p3.Id]
	if comps.Arr[a][b] != 2 || comps.Arr[b][a] != 2 {
		t.Fatalf("p1/p2 should be compared twice, got %d/%d", comps.Arr[a][b], comps.Arr[b][a])
	}
	if comps.Arr[a][c] != 1 || comps.Arr[b][c] != 1 {
		t.Fatalf("p1/p3 and p2/p3 should be compared once, got %d and %d", comps.Arr[a][c], comps.Arr[b][c])
	}
	for i := range projects {
		for j := range projects {
			if comps.Arr[i][j] != comps.Arr[j][i] {
				t.Fatalf("matrix not symmetric at [%d][%d]", i, j)
			}
		}
	}
}

func TestUpdateProjectComparisonCountEmptyPrevSeenIsNoop(t *testing.T) {
	p1 := testProject("one")
	p2 := testProject("two")
	comps := CreateComparisons([]*models.Project{p1, p2}, nil)

	comps.UpdateProjectComparisonCount(nil, p2.Id)
	comps.UpdateProjectComparisonCount([]models.JudgedProject{}, p1.Id)

	for i := range comps.Arr {
		for j := range comps.Arr[i] {
			if comps.Arr[i][j] != 0 {
				t.Fatalf("Arr[%d][%d] = %d, want 0", i, j, comps.Arr[i][j])
			}
		}
	}
}

func TestFindLeastCompared(t *testing.T) {
	p1 := testProject("one")
	p2 := testProject("two")
	p3 := testProject("three")
	p4 := testProject("four")

	comps := CreateComparisons([]*models.Project{p1, p2, p3, p4}, nil)
	if got := comps.FindLeastCompared(nil, nil); got != nil {
		t.Fatalf("expected nil for empty projects, got %v", got)
	}
	if got := comps.FindLeastCompared([]*models.Project{p1, p2, p3}, nil); got != p1 {
		t.Fatalf("expected projects[0] when prevSeen is empty, got %v", got)
	}

	comps.UpdateProjectComparisonCount([]models.JudgedProject{{ProjectId: p4.Id}}, p1.Id)
	comps.UpdateProjectComparisonCount([]models.JudgedProject{{ProjectId: p4.Id}}, p1.Id)
	prevSeen := []models.JudgedProject{{ProjectId: p4.Id}}

	// p1 has 2 comparisons with p4; p2 and p3 tie at 0, so earliest p2 wins.
	got := comps.FindLeastCompared([]*models.Project{p1, p2, p3}, prevSeen)
	if got != p2 {
		t.Fatalf("expected least compared project p2, got %v", got)
	}
	got = comps.FindLeastCompared([]*models.Project{p1, p2}, prevSeen)
	if got != p2 {
		t.Fatalf("expected least compared project p2 over p1, got %v", got)
	}
}

func TestComparisonsConcurrentAccessAndReloadSwap(t *testing.T) {
	projects := []*models.Project{
		testProject("one"),
		testProject("two"),
		testProject("three"),
		testProject("four"),
	}
	comps := CreateComparisons(projects, nil)
	prevSeen := []models.JudgedProject{{ProjectId: projects[0].Id}}

	var wg sync.WaitGroup
	for g := range 50 {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := range 100 {
				switch (g + i) % 3 {
				case 0:
					comps.UpdateProjectComparisonCount(prevSeen, projects[1+(g%3)].Id)
				case 1:
					_ = comps.FindLeastCompared(projects, prevSeen)
				case 2:
					// Build off-lock, then swap through the production method.
					repl := CreateComparisons(projects, nil)
					comps.Replace(repl)
				}
			}
		}(g)
	}
	wg.Wait()

	if got := comps.FindLeastCompared(projects, prevSeen); got == nil {
		t.Fatal("expected a project after concurrent access")
	}
}

func TestComparisonsReplace(t *testing.T) {
	p1 := testProject("one")
	p2 := testProject("two")
	p3 := testProject("three")

	comps := CreateComparisons([]*models.Project{p1, p2}, nil)
	comps.UpdateProjectComparisonCount([]models.JudgedProject{{ProjectId: p1.Id}}, p2.Id)
	if comps.Arr[comps.IdNumMap[p1.Id]][comps.IdNumMap[p2.Id]] != 1 {
		t.Fatal("setup: expected p1/p2 to be compared once")
	}

	repl := CreateComparisons([]*models.Project{p2, p3}, nil)
	comps.Replace(repl)

	if len(comps.IdNumMap) != 2 {
		t.Fatalf("IdNumMap has %d entries, want 2", len(comps.IdNumMap))
	}
	if _, ok := comps.IdNumMap[p1.Id]; ok {
		t.Fatal("old project p1 should be gone after Replace")
	}
	b, ok := comps.IdNumMap[p2.Id]
	if !ok || b != 0 {
		t.Fatalf("p2 index = %d (ok=%v), want 0", b, ok)
	}
	c, ok := comps.IdNumMap[p3.Id]
	if !ok || c != 1 {
		t.Fatalf("p3 index = %d (ok=%v), want 1", c, ok)
	}
	if len(comps.Arr) != 2 {
		t.Fatalf("Arr has %d rows, want 2", len(comps.Arr))
	}
	for i := range comps.Arr {
		if len(comps.Arr[i]) != 2 {
			t.Fatalf("row %d has %d columns, want 2", i, len(comps.Arr[i]))
		}
		for j := range comps.Arr[i] {
			if comps.Arr[i][j] != 0 {
				t.Fatalf("Arr[%d][%d] = %d, want old counts cleared", i, j, comps.Arr[i][j])
			}
		}
	}
}
