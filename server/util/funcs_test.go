package util

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"server/models"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestGenerateToken(t *testing.T) {
	token1, err := GenerateToken()
	if err != nil {
		t.Fatalf("first call returned error: %v", err)
	}
	token2, err := GenerateToken()
	if err != nil {
		t.Fatalf("second call returned error: %v", err)
	}

	if len(token1) != 16 {
		t.Fatalf("token length = %d, want 16", len(token1))
	}
	for _, r := range token1 {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			t.Fatalf("token contains invalid rune %q", r)
		}
	}
	if token1 == token2 {
		t.Fatalf("two generated tokens should differ, both were %q", token1)
	}
}

func TestGetFullHostname(t *testing.T) {
	gin.SetMode(gin.TestMode)
	newCtx := func() *gin.Context {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		c.Request.Host = "jury.example:8080"
		c.Request.TLS = nil
		return c
	}

	c := newCtx()
	if got := GetFullHostname(c); got != "http://jury.example:8080" {
		t.Fatalf("without TLS got %q", got)
	}

	c = newCtx()
	c.Request.TLS = &tls.ConnectionState{}
	if got := GetFullHostname(c); got != "https://jury.example:8080" {
		t.Fatalf("with TLS got %q", got)
	}
}

func TestFindSeenProjectIndex(t *testing.T) {
	a := primitive.NewObjectID()
	b := primitive.NewObjectID()
	c := primitive.NewObjectID()
	judge := &models.Judge{SeenProjects: []models.JudgedProject{
		{ProjectId: a},
		{ProjectId: b},
		{ProjectId: c},
	}}

	tests := []struct {
		name  string
		judge *models.Judge
		id    primitive.ObjectID
		want  int
	}{
		{name: "found at start", judge: judge, id: a, want: 0},
		{name: "found at end", judge: judge, id: c, want: 2},
		{name: "not found", judge: judge, id: primitive.NewObjectID(), want: -1},
		{name: "empty seen", judge: &models.Judge{}, id: a, want: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FindSeenProjectIndex(tt.judge, tt.id); got != tt.want {
				t.Fatalf("FindSeenProjectIndex() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestRankingToString(t *testing.T) {
	a := primitive.NewObjectID()
	b := primitive.NewObjectID()

	tests := []struct {
		name     string
		rankings []primitive.ObjectID
		want     string
	}{
		{name: "empty", rankings: []primitive.ObjectID{}, want: "[]"},
		{name: "one", rankings: []primitive.ObjectID{a}, want: "[" + a.Hex() + "]"},
		{name: "two", rankings: []primitive.ObjectID{a, b}, want: "[" + a.Hex() + ", " + b.Hex() + "]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RankingToString(tt.rankings); got != tt.want {
				t.Fatalf("RankingToString() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStructToString(t *testing.T) {
	type sample struct {
		Name  string
		Count int
	}
	got := StructToString(sample{Name: "x", Count: 3})
	want := "{Name: x, Count: 3}"
	if got != want {
		t.Fatalf("StructToString() = %q, want %q", got, want)
	}
}

func TestStructToStringWithoutNils(t *testing.T) {
	type sample struct {
		First  *string
		Second *int
		Third  *bool
		Fourth *string
	}
	allNil := StructToStringWithoutNils(sample{})
	if allNil != "{}" {
		t.Fatalf("all nil fields = %q, want {}", allNil)
	}

	first := "hello"
	second := 42
	third := true
	got := StructToStringWithoutNils(sample{
		First:  &first,
		Second: &second,
		Third:  &third,
	})
	want := "{First: hello, Second: 42, Third: true}"
	if got != want {
		t.Fatalf("mixed fields = %q, want %q", got, want)
	}
}

// Extra beyond the plan: the server-side URL validation added for [D6].
func TestIsValidHTTPURL(t *testing.T) {
	tests := []struct {
		raw  string
		want bool
	}{
		{raw: "http://example.com", want: true},
		{raw: "https://example.com/path?q=1", want: true},
		{raw: "https://example.com", want: true},
		{raw: "  https://example.com  ", want: true},
		{raw: "javascript:alert(1)", want: false},
		{raw: "JAVASCRIPT:alert(1)", want: false},
		{raw: "data:text/html,hi", want: false},
		{raw: "vbscript:msgbox(1)", want: false},
		{raw: "ftp://example.com/file", want: false},
		{raw: "", want: false},
		{raw: "not a url", want: false},
		{raw: "http://", want: false},
	}
	for _, tt := range tests {
		if got := IsValidHTTPURL(tt.raw); got != tt.want {
			t.Errorf("IsValidHTTPURL(%q) = %v, want %v", tt.raw, got, tt.want)
		}
	}
}
