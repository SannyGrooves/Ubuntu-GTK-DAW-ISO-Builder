package logging

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

const fakeToken = "ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func TestRedactRegisteredAndPatterns(t *testing.T) {
	r := NewRedactor()
	r.Add("s3cret-value")
	got := r.Redact("a s3cret-value b " + fakeToken + " c github_pat_11ABCDEFG0123456789_abcdefghijkl")
	if strings.Contains(got, "s3cret-value") || strings.Contains(got, "ghp_") || strings.Contains(got, "github_pat_") {
		t.Fatalf("secret leaked: %q", got)
	}
	if strings.Count(got, Mask) != 3 {
		t.Fatalf("want 3 masks, got %q", got)
	}
}

func TestShortSecretIgnored(t *testing.T) {
	r := NewRedactor()
	r.Add("ab")
	if got := r.Redact("abc"); got != "abc" {
		t.Fatalf("short secret should be ignored, got %q", got)
	}
}

func TestLoggerRedactsMessageAttrsGroupsAndErrors(t *testing.T) {
	var buf bytes.Buffer
	r := NewRedactor()
	r.Add("token-value-1234")
	log := New(&buf, r, slog.LevelDebug)
	log.With("pre", "token-value-1234").Info("using token-value-1234",
		"tok", fakeToken,
		slog.Group("g", "inner", "token-value-1234"),
		"err", errors.New("auth failed for token-value-1234"),
		"list", []string{"x", "token-value-1234"},
	)
	out := buf.String()
	if strings.Contains(out, "token-value-1234") || strings.Contains(out, "ghp_") {
		t.Fatalf("secret leaked in log: %s", out)
	}
	if !strings.Contains(out, Mask) {
		t.Fatalf("expected mask in log: %s", out)
	}
}

func TestLineWriterRedactsAcrossChunks(t *testing.T) {
	var buf bytes.Buffer
	r := NewRedactor()
	r.Add("splitsecret")
	lw := NewLineWriter(&buf, r)
	_, _ = lw.Write([]byte("hello split"))
	_, _ = lw.Write([]byte("secret world\nnext "))
	_, _ = lw.Write([]byte("line splitsecret"))
	if err := lw.Flush(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "splitsecret") {
		t.Fatalf("secret leaked: %q", buf.String())
	}
	if buf.String() != "hello "+Mask+" world\nnext line "+Mask {
		t.Fatalf("unexpected output %q", buf.String())
	}
}
