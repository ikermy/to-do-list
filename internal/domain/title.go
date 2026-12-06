package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxTitleLength is the maximum number of runes allowed in a task title.
const MaxTitleLength = 500

// TaskTitle is a value object: once constructed it always holds a valid,
// normalized (trimmed) title. The only way to obtain one is NewTaskTitle.
type TaskTitle struct {
	value string
}

// NewTaskTitle validates and normalizes a raw title.
func NewTaskTitle(raw string) (TaskTitle, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return TaskTitle{}, ErrTaskTitleEmpty
	}
	if utf8.RuneCountInString(trimmed) > MaxTitleLength {
		return TaskTitle{}, ErrTaskTitleTooLong
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return TaskTitle{}, ErrTaskTitleInvalid
		}
	}
	return TaskTitle{value: trimmed}, nil
}

// String returns the normalized title.
func (t TaskTitle) String() string { return t.value }

// IsZero reports whether the title is the zero value.
func (t TaskTitle) IsZero() bool { return t.value == "" }
