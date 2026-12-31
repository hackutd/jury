package funcs

import (
	"os"
	"strings"
	"testing"
)

func TestCheckEmail(t *testing.T) {
	tests := []struct {
		email string
		want  bool
	}{
		{email: "alice@example.com", want: true},
		{email: "alice.bob+tag@sub.example.com", want: true},
		{email: "Name <a@b.com>", want: true},
		{email: "not-an-email", want: false},
		{email: "a.b.com", want: false},
		{email: "", want: false},
	}
	for _, tt := range tests {
		if got := CheckEmail(tt.email); got != tt.want {
			t.Errorf("CheckEmail(%q) = %v, want %v", tt.email, got, tt.want)
		}
	}
}

func TestFillTemplate(t *testing.T) {
	name := "Ada Lovelace"
	baseURL := "https://jury.example.com"
	code := "12345678"
	appName := "Jury"

	html, err := FillTemplate(name, baseURL, code, appName)
	if err != nil {
		t.Fatalf("FillTemplate returned error: %v", err)
	}
	got := string(html)

	for _, want := range []string{
		name,
		appName,
		baseURL + "/judge/login",
		baseURL + "/judge/login?code=" + code,
		"1234",
		"5678",
		code,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("FillTemplate output does not contain %q", want)
		}
	}
}

func TestFillTemplateEscapesHTML(t *testing.T) {
	html, err := FillTemplate(`<script>alert("x")</script>`, "https://jury.example.com", "12345678", "Jury")
	if err != nil {
		t.Fatalf("FillTemplate returned error: %v", err)
	}
	got := string(html)
	if strings.Contains(got, `<script>`) {
		t.Errorf("FillTemplate output contains unescaped script tag")
	}
	if !strings.Contains(got, "&lt;script&gt;") {
		t.Errorf("FillTemplate output does not contain escaped name")
	}
}

func TestFillTemplateDoesNotDependOnWorkingDirectory(t *testing.T) {
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatalf("failed to change working directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(origDir); err != nil {
			t.Errorf("failed to restore working directory: %v", err)
		}
	})

	if _, err := FillTemplate("Ada Lovelace", "https://jury.example.com", "12345678", "Jury"); err != nil {
		t.Fatalf("FillTemplate returned error outside package directory: %v", err)
	}
}
