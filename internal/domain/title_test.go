package domain_test

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"joon/internal/domain"
)

func TestNewTaskTitle_Valid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "simple", input: "Buy milk", expected: "Buy milk"},
		{name: "trims surrounding whitespace", input: "  hello  ", expected: "hello"},
		{name: "cyrillic", input: "Купить хлеб", expected: "Купить хлеб"},
		{name: "emoji", input: "🚀 deploy", expected: "🚀 deploy"},
		{name: "max length", input: strings.Repeat("а", domain.MaxTitleLength), expected: strings.Repeat("а", domain.MaxTitleLength)},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			title, err := domain.NewTaskTitle(tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := title.String(); got != tc.expected {
				t.Fatalf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

func TestNewTaskTitle_Invalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  error
	}{
		{name: "empty", input: "", want: domain.ErrTaskTitleEmpty},
		{name: "whitespace only", input: "   \t\n ", want: domain.ErrTaskTitleEmpty},
		{name: "too long", input: strings.Repeat("x", domain.MaxTitleLength+1), want: domain.ErrTaskTitleTooLong},
		{name: "control char", input: "bad\x00title", want: domain.ErrTaskTitleInvalid},
		{name: "newline in middle", input: "line1\nline2", want: domain.ErrTaskTitleInvalid},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := domain.NewTaskTitle(tc.input)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got error %v, want %v", err, tc.want)
			}
		})
	}
}

func FuzzNewTaskTitle(f *testing.F) {
	seeds := []string{
		"hello",
		"  padded  ",
		"",
		"🚀",
		"Купить молоко",
		strings.Repeat("x", domain.MaxTitleLength),
		strings.Repeat("x", domain.MaxTitleLength+1),
		"a\x00b",
		"\u2028",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		title, err := domain.NewTaskTitle(raw)
		if err != nil {
			if !errors.Is(err, domain.ErrTaskTitleEmpty) &&
				!errors.Is(err, domain.ErrTaskTitleTooLong) &&
				!errors.Is(err, domain.ErrTaskTitleInvalid) {
				t.Fatalf("unexpected error for %q: %v", raw, err)
			}
			return
		}

		got := title.String()
		if got == "" {
			t.Fatalf("valid title is empty for input %q", raw)
		}
		if got != strings.TrimSpace(got) {
			t.Fatalf("title is not trimmed: %q", got)
		}
		if utf8.RuneCountInString(got) > domain.MaxTitleLength {
			t.Fatalf("title exceeds max length: %d", utf8.RuneCountInString(got))
		}
	})
}
