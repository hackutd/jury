package judging

import (
	"reflect"
	"testing"

	"server/models"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestAggregateRankingCases(t *testing.T) {
	a := primitive.NewObjectID()
	b := primitive.NewObjectID()
	c := primitive.NewObjectID()
	d := primitive.NewObjectID()
	e := primitive.NewObjectID()

	seen := func(ids ...primitive.ObjectID) []models.JudgedProject {
		out := make([]models.JudgedProject, 0, len(ids))
		for _, id := range ids {
			out = append(out, models.JudgedProject{ProjectId: id})
		}
		return out
	}

	tests := []struct {
		name  string
		judge *models.Judge
		want  []models.AggRanking
	}{
		{
			name:  "no seen projects and no rankings",
			judge: &models.Judge{},
			want:  []models.AggRanking{},
		},
		{
			name: "three ranked zero unranked",
			judge: &models.Judge{
				SeenProjects: seen(a, b, c),
				Rankings:     []primitive.ObjectID{a, b, c},
			},
			want: []models.AggRanking{
				{ProjectId: a, Score: 2},
				{ProjectId: b, Score: 0},
				{ProjectId: c, Score: -2},
			},
		},
		{
			name: "three ranked two unranked",
			judge: &models.Judge{
				SeenProjects: seen(a, b, c, d, e),
				Rankings:     []primitive.ObjectID{a, b, c},
			},
			want: []models.AggRanking{
				{ProjectId: a, Score: 4},
				{ProjectId: b, Score: 2},
				{ProjectId: c, Score: 0},
				{ProjectId: d, Score: -3},
				{ProjectId: e, Score: -3},
			},
		},
		{
			name: "zero ranked two unranked",
			judge: &models.Judge{
				SeenProjects: seen(a, b),
				Rankings:     []primitive.ObjectID{},
			},
			want: []models.AggRanking{
				{ProjectId: a, Score: 0},
				{ProjectId: b, Score: 0},
			},
		},
		{
			name: "ranked first then unranked in seen order",
			judge: &models.Judge{
				SeenProjects: seen(d, b, e, a, c),
				Rankings:     []primitive.ObjectID{c, b},
			},
			want: []models.AggRanking{
				{ProjectId: c, Score: 4},
				{ProjectId: b, Score: 2},
				{ProjectId: d, Score: -2},
				{ProjectId: e, Score: -2},
				{ProjectId: a, Score: -2},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := AggregateRanking(tt.judge)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("AggregateRanking() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestAggregateRankingProperties(t *testing.T) {
	for rc := range 6 {
		for uc := range 6 {
			if rc == 0 && uc == 0 {
				continue
			}

			ids := make([]primitive.ObjectID, 0, rc+uc)
			seen := make([]models.JudgedProject, 0, rc+uc)
			for range rc + uc {
				id := primitive.NewObjectID()
				ids = append(ids, id)
				seen = append(seen, models.JudgedProject{ProjectId: id})
			}
			rankings := append([]primitive.ObjectID(nil), ids[:rc]...)

			got := AggregateRanking(&models.Judge{
				SeenProjects: seen,
				Rankings:     rankings,
			})

			if len(got) != rc+uc {
				t.Fatalf("rc=%d uc=%d: got %d rankings, want %d", rc, uc, len(got), rc+uc)
			}

			for i := 0; i < rc; i++ {
				if got[i].ProjectId != ids[i] {
					t.Fatalf("rc=%d uc=%d: ranked[%d] id mismatch", rc, uc, i)
				}
				if i > 0 && got[i].Score != got[i-1].Score-2 {
					t.Fatalf("rc=%d uc=%d: scores should decrease by 2, got %d then %d", rc, uc, got[i-1].Score, got[i].Score)
				}
			}

			if rc > 0 {
				lowestRanked := got[rc-1].Score
				wantLowest := int64(uc - rc + 1)
				if lowestRanked != wantLowest {
					t.Fatalf("rc=%d uc=%d: lowest ranked score = %d, want %d", rc, uc, lowestRanked, wantLowest)
				}
				if lowestRanked <= int64(-rc) {
					t.Fatalf("rc=%d uc=%d: lowest ranked score %d should be greater than unranked score %d", rc, uc, lowestRanked, -rc)
				}
			}

			for i := rc; i < rc+uc; i++ {
				if got[i].ProjectId != ids[i] {
					t.Fatalf("rc=%d uc=%d: unranked[%d] id mismatch", rc, uc, i-rc)
				}
				if got[i].Score != int64(-rc) {
					t.Fatalf("rc=%d uc=%d: unranked score = %d, want %d", rc, uc, got[i].Score, -rc)
				}
			}
		}
	}
}

func TestRemoveId(t *testing.T) {
	id := primitive.NewObjectID()
	scoresWithId := &ProjectScoresWithId{
		ProjectId:  id,
		Score:      12,
		Stars:      3,
		TrackStars: map[string]int64{"AI": 2},
	}

	got := removeId(scoresWithId)
	want := &ProjectScores{
		Score:      12,
		Stars:      3,
		TrackStars: map[string]int64{"AI": 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("removeId() = %#v, want %#v", got, want)
	}
}
