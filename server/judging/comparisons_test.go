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

func TestRemoveSliceItem(t *testing.T) {
	tests := []struct {
		name  string
		input []int
		index int
		want  []int
	}{
		{name: "first", input: []int{1, 2, 3}, index: 0, want: []int{2, 3}},
		{name: "middle", input: []int{1, 2, 3}, index: 1, want: []int{1, 3}},
		{name: "last", input: []int{1, 2, 3}, index: 2, want: []int{1, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := removeSliceItem(tt.input, tt.index)
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("got %v, want %v", got, tt.want)
				}
			}
		})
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

func TestAddProjectToComparisons(t *testing.T) {
	p1 := testProject("one")
	p2 := testProject("two")
	comps := CreateComparisons([]*models.Project{p1, p2}, nil)

	p3 := testProject("three")
	if err := comps.AddProjectToComparisons(p3); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	idx, ok := comps.IdNumMap[p3.Id]
	if !ok || idx != 2 {
		t.Fatalf("new project index = %d (ok=%v), want 2", idx, ok)
	}
	if len(comps.Arr) != 3 {
		t.Fatalf("Arr has %d rows, want 3", len(comps.Arr))
	}
	for i := range comps.Arr {
		if len(comps.Arr[i]) != 3 {
			t.Fatalf("row %d has length %d, want 3", i, len(comps.Arr[i]))
		}
	}
	a := comps.IdNumMap[p1.Id]
	b := comps.IdNumMap[p2.Id]
	if comps.Arr[a][b] != 0 || comps.Arr[a][idx] != 0 || comps.Arr[idx][a] != 0 {
		t.Fatal("new project should start with zero comparisons")
	}

	// Adding the same project again must fail without changing the matrix.
	if err := comps.AddProjectToComparisons(p3); err == nil {
		t.Fatal("expected error when adding a duplicate project")
	}
	if len(comps.Arr) != 3 || len(comps.IdNumMap) != 3 {
		t.Fatalf("duplicate add mutated state: rows=%d ids=%d", len(comps.Arr), len(comps.IdNumMap))
	}
	if comps.IdNumMap[p3.Id] != idx {
		t.Fatalf("duplicate add changed index to %d, want %d", comps.IdNumMap[p3.Id], idx)
	}
}

func TestRemoveProjectFromComparison(t *testing.T) {
	p1 := testProject("one")
	p2 := testProject("two")
	p3 := testProject("three")
	judge := &models.Judge{SeenProjects: []models.JudgedProject{
		{ProjectId: p1.Id},
		{ProjectId: p2.Id},
		{ProjectId: p3.Id},
	}}
	comps := CreateComparisons([]*models.Project{p1, p2, p3}, []*models.Judge{judge})

	// Remove the middle project.
	if err := comps.RemoveProjectFromComparison(p2.Id); err != nil {
		t.Fatalf("unexpected error removing p2: %v", err)
	}
	if _, ok := comps.IdNumMap[p2.Id]; ok {
		t.Fatal("p2 should be removed from IdNumMap")
	}
	if len(comps.IdNumMap) != 2 || len(comps.Arr) != 2 {
		t.Fatalf("after removing p2: ids=%d rows=%d, want 2/2", len(comps.IdNumMap), len(comps.Arr))
	}
	if comps.IdNumMap[p1.Id] != 0 || comps.IdNumMap[p3.Id] != 1 {
		t.Fatalf("indexes not shifted after removing p2: p1=%d p3=%d",
			comps.IdNumMap[p1.Id], comps.IdNumMap[p3.Id])
	}
	if comps.Arr[0][1] != 1 || comps.Arr[1][0] != 1 {
		t.Fatalf("p1/p3 comparison count = %d/%d, want 1/1", comps.Arr[0][1], comps.Arr[1][0])
	}
	if comps.Arr[0][0] != 0 || comps.Arr[1][1] != 0 {
		t.Fatal("diagonal should remain zero after removal")
	}

	// Remove the first project (now at index 0).
	if err := comps.RemoveProjectFromComparison(p1.Id); err != nil {
		t.Fatalf("unexpected error removing p1: %v", err)
	}
	if len(comps.IdNumMap) != 1 || len(comps.Arr) != 1 {
		t.Fatalf("after removing p1: ids=%d rows=%d, want 1/1", len(comps.IdNumMap), len(comps.Arr))
	}
	if comps.IdNumMap[p3.Id] != 0 {
		t.Fatalf("p3 index = %d, want 0", comps.IdNumMap[p3.Id])
	}

	// Removing an unknown project is a no-op.
	if err := comps.RemoveProjectFromComparison(primitive.NewObjectID()); err != nil {
		t.Fatalf("unexpected error removing unknown project: %v", err)
	}
	if len(comps.IdNumMap) != 1 || len(comps.Arr) != 1 {
		t.Fatalf("unknown removal changed state: ids=%d rows=%d", len(comps.IdNumMap), len(comps.Arr))
	}

	// Remove the last remaining project.
	if err := comps.RemoveProjectFromComparison(p3.Id); err != nil {
		t.Fatalf("unexpected error removing p3: %v", err)
	}
	if len(comps.IdNumMap) != 0 || len(comps.Arr) != 0 {
		t.Fatalf("after removing all projects: ids=%d rows=%d, want 0/0", len(comps.IdNumMap), len(comps.Arr))
	}
}
