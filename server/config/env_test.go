package config

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func unsetEnvForTest(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("os.Unsetenv(%q): %v", key, err)
	}
}

func TestGetOptEnv(t *testing.T) {
	const key = "JURY_TEST_OPT_ENV"

	t.Run("missing returns default", func(t *testing.T) {
		unsetEnvForTest(t, key)
		if got := GetOptEnv(key, "fallback"); got != "fallback" {
			t.Fatalf("GetOptEnv(missing) = %q, want fallback", got)
		}
	})

	t.Run("set returns value", func(t *testing.T) {
		t.Setenv(key, "value")
		if got := GetOptEnv(key, "fallback"); got != "value" {
			t.Fatalf("GetOptEnv(set) = %q, want value", got)
		}
	})

	t.Run("empty returns empty not default", func(t *testing.T) {
		t.Setenv(key, "")
		if got := GetOptEnv(key, "fallback"); got != "" {
			t.Fatalf("GetOptEnv(empty) = %q, want empty string", got)
		}
	})
}

func TestHasEnv(t *testing.T) {
	const key = "JURY_TEST_HAS_ENV"

	t.Run("set non-empty", func(t *testing.T) {
		t.Setenv(key, "value")
		if !hasEnv(key) {
			t.Fatal("hasEnv should be true for non-empty value")
		}
	})

	t.Run("set empty", func(t *testing.T) {
		t.Setenv(key, "")
		if hasEnv(key) {
			t.Fatal("hasEnv should be false for empty value")
		}
	})

	t.Run("unset", func(t *testing.T) {
		unsetEnvForTest(t, key)
		if hasEnv(key) {
			t.Fatal("hasEnv should be false for unset variable")
		}
	})
}

func TestGetEnvReturnsValue(t *testing.T) {
	const key = "JURY_TEST_GET_ENV"
	t.Setenv(key, "abc")
	if got := GetEnv(key); got != "abc" {
		t.Fatalf("GetEnv() = %q, want abc", got)
	}
}

// configSubprocessEnv builds the child environment for the helper process
// below, stripping all variables CheckEnv reads so each scenario is isolated.
func configSubprocessEnv(overrides map[string]string) []string {
	excluded := map[string]bool{"JURY_TEST_CONFIG_HELPER": true, "JURY_TEST_MISSING_ENV": true}
	for _, key := range requiredEnvs {
		excluded[key] = true
	}
	for _, key := range smtpEnvs {
		excluded[key] = true
	}
	for _, key := range sendgridEnvs {
		excluded[key] = true
	}

	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if excluded[key] {
			continue
		}
		env = append(env, kv)
	}
	for key, value := range overrides {
		env = append(env, key+"="+value)
	}
	return env
}

// TestConfigSubprocessHelper is not a real test: it is the child process entry
// point used to exercise paths that call log.Fatalf.
func TestConfigSubprocessHelper(t *testing.T) {
	switch os.Getenv("JURY_TEST_CONFIG_HELPER") {
	case "checkenv":
		CheckEnv()
	case "getenv":
		GetEnv("JURY_TEST_MISSING_ENV")
	}
}

func runConfigHelper(t *testing.T, helper string, overrides map[string]string) (error, string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestConfigSubprocessHelper$")
	env := configSubprocessEnv(overrides)
	env = append(env, "JURY_TEST_CONFIG_HELPER="+helper)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return err, string(out)
}

func TestCheckEnv(t *testing.T) {
	validSMTP := map[string]string{
		"JURY_ADMIN_PASSWORD": "secret",
		"EMAIL_FROM":          "jury@example.com",
		"EMAIL_HOST":          "smtp.example.com",
		"EMAIL_USERNAME":      "user",
		"EMAIL_PASSWORD":      "pass",
	}
	validSendGrid := map[string]string{
		"JURY_ADMIN_PASSWORD": "secret",
		"EMAIL_FROM":          "jury@example.com",
		"SENDGRID_API_KEY":    "key",
		"EMAIL_FROM_NAME":     "Jury",
	}
	with := func(base map[string]string, extra map[string]string) map[string]string {
		out := make(map[string]string, len(base)+len(extra))
		for k, v := range base {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	without := func(base map[string]string, key string) map[string]string {
		out := make(map[string]string, len(base))
		for k, v := range base {
			if k != key {
				out[k] = v
			}
		}
		return out
	}

	tests := []struct {
		name      string
		env       map[string]string
		wantFatal bool
		wantMsg   string
	}{
		{name: "required plus SMTP", env: validSMTP},
		{name: "required plus SendGrid", env: validSendGrid},
		{
			name: "complete SMTP tolerates partial SendGrid",
			env:  with(validSMTP, map[string]string{"SENDGRID_API_KEY": "key"}),
		},
		{
			name: "complete SendGrid tolerates partial SMTP",
			env:  with(validSendGrid, map[string]string{"EMAIL_HOST": "smtp.example.com"}),
		},
		{
			name:      "missing admin password",
			env:       without(validSMTP, "JURY_ADMIN_PASSWORD"),
			wantFatal: true,
			wantMsg:   "JURY_ADMIN_PASSWORD",
		},
		{
			name:      "empty admin password",
			env:       with(validSMTP, map[string]string{"JURY_ADMIN_PASSWORD": ""}),
			wantFatal: true,
			wantMsg:   "JURY_ADMIN_PASSWORD",
		},
		{
			name:      "missing email from",
			env:       without(validSMTP, "EMAIL_FROM"),
			wantFatal: true,
			wantMsg:   "EMAIL_FROM",
		},
		{
			name:      "incomplete SMTP and no SendGrid",
			env:       without(validSMTP, "EMAIL_HOST"),
			wantFatal: true,
			wantMsg:   "either all envs for smtp or sendgrid",
		},
		{
			name: "partial SMTP and partial SendGrid",
			env: map[string]string{
				"JURY_ADMIN_PASSWORD": "secret",
				"EMAIL_FROM":          "jury@example.com",
				"EMAIL_HOST":          "smtp.example.com",
				"SENDGRID_API_KEY":    "key",
			},
			wantFatal: true,
			wantMsg:   "either all envs for smtp or sendgrid",
		},
		{
			name:      "only required variables",
			env:       map[string]string{"JURY_ADMIN_PASSWORD": "secret", "EMAIL_FROM": "jury@example.com"},
			wantFatal: true,
			wantMsg:   "either all envs for smtp or sendgrid",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err, out := runConfigHelper(t, "checkenv", tt.env)
			if tt.wantFatal {
				if err == nil {
					t.Fatalf("CheckEnv should have exited with an error, output:\n%s", out)
				}
				if !strings.Contains(out, tt.wantMsg) {
					t.Fatalf("CheckEnv output = %q, want it to contain %q", out, tt.wantMsg)
				}
				return
			}
			if err != nil {
				t.Fatalf("CheckEnv should have succeeded, got error: %v\n%s", err, out)
			}
		})
	}
}

func TestGetEnvMissingExits(t *testing.T) {
	err, out := runConfigHelper(t, "getenv", nil)
	if err == nil {
		t.Fatalf("GetEnv should have exited for a missing variable, output:\n%s", out)
	}
	if !strings.Contains(out, "JURY_TEST_MISSING_ENV") {
		t.Fatalf("GetEnv output = %q, want it to contain the missing key", out)
	}
}
