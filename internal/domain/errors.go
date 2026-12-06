package domain

import "errors"

var (
	// ErrTaskNotFound is returned when a task does not exist.
	ErrTaskNotFound = errors.New("task not found")
	// ErrTaskTitleEmpty is returned when a title is empty or whitespace only.
	ErrTaskTitleEmpty = errors.New("task title must not be empty")
	// ErrTaskTitleTooLong is returned when a title exceeds MaxTitleLength runes.
	ErrTaskTitleTooLong = errors.New("task title is too long")
	// ErrTaskTitleInvalid is returned when a title contains control characters.
	ErrTaskTitleInvalid = errors.New("task title contains invalid characters")
	// ErrVersionConflict is returned on optimistic locking conflicts.
	ErrVersionConflict = errors.New("task version conflict")
)
