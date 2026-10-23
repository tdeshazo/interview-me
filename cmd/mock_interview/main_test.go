package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tdeshazo/interview-me/internal/indexer"
)

func TestCaptureResumeAndShow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "interview.json")
	var out, diagnostics bytes.Buffer
	for _, answer := range []string{"First paragraph.\n\nSecond paragraph.\n", "Another answer"} {
		out.Reset()
		if err := run([]string{"-session", path, "-question", "What did you learn?", "-answer-file", "-"}, strings.NewReader(answer), &out, &diagnostics); err != nil {
			t.Fatal(err)
		}
		var pair indexer.QuestionAnswerPair
		if err := json.Unmarshal(out.Bytes(), &pair); err != nil {
			t.Fatal(err)
		}
		if pair.Answer != answer || pair.ID >= 0 {
			t.Fatalf("capture = %+v", pair)
		}
	}
	out.Reset()
	if err := run([]string{"-session", path, "-show"}, nil, &out, &diagnostics); err != nil {
		t.Fatal(err)
	}
	var pairs []indexer.QuestionAnswerPair
	if err := json.Unmarshal(out.Bytes(), &pairs); err != nil {
		t.Fatal(err)
	}
	if len(pairs) != 2 || pairs[0].ID == pairs[1].ID {
		t.Fatalf("resumed transcript = %+v", pairs)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("permissions = %o", info.Mode().Perm())
	}
}

func TestRejectedCapturePreservesTranscript(t *testing.T) {
	for _, original := range []string{
		`[{"id":-1,"question":"Question","answer":"Answer"}]`,
		`broken json`,
		`[{"id":-1,"question":"Q","answer":"A"},{"id":-1,"question":"Q2","answer":"A2"}]`,
	} {
		t.Run(original, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "interview.json")
			if err := os.WriteFile(path, []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err := run([]string{"-session", path, "-question", "Q", "-answer-file", "-"}, strings.NewReader(" \n"), &out, &out)
			if err == nil {
				t.Fatal("expected rejection")
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != original {
				t.Fatal("transcript modified on error")
			}
		})
	}
}

func TestInteractiveAnswer(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"One\n\nTwo\n.\nignored", "One\n\nTwo\n"},
		{"Last line without newline", "Last line without newline"},
		{"Windows\r\n.\r\n", "Windows\r\n"},
		{strings.Repeat("a", 70000) + "\n.\n", strings.Repeat("a", 70000) + "\n"},
	} {
		got, err := readAnswer(strings.NewReader(tc.input))
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Fatalf("answer length = %d, want %d", len(got), len(tc.want))
		}
	}
}

func TestLockedTranscript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "interview.json")
	if err := os.WriteFile(path+".lock", nil, 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"-session", path, "-question", "Q", "-answer-file", "-"}, strings.NewReader("A"), &out, &out); err == nil {
		t.Fatal("expected lock error")
	}
}

func TestImportRequiresConfigurationAndKeepsAnswers(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	path := filepath.Join(t.TempDir(), "interview.json")
	original := `[{"id":-1,"question":"Q","answer":"A"}]`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"-session", path, "-import"}, nil, &out, &out); err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("error = %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != original {
		t.Fatal("answers changed after failed import")
	}
}
