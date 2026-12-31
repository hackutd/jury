package funcs

import (
	"net"
	"os"
	"strings"
	"testing"
	"time"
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

func TestSendEmailEnforcesSessionDeadline(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to start test server: %v", err)
	}
	defer ln.Close()

	host, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("failed to split listener address: %v", err)
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		<-done // Accept the connection but never send an SMTP greeting.
	}()

	const timeout = 100 * time.Millisecond
	result := make(chan error, 1)
	start := time.Now()
	go func() {
		result <- sendEmail(host, port, timeout, nil, "from@example.com", []string{"to@example.com"}, []byte("Subject: test\r\n\r\nbody"))
	}()

	select {
	case err := <-result:
		if err == nil {
			t.Fatal("expected sendEmail to fail on a stalled server")
		}
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("sendEmail took %v, expected it to stop near the %v deadline", elapsed, timeout)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("sendEmail did not return after the connection deadline")
	}
}
