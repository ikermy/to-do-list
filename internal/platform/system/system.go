package system

import (
	"time"

	"github.com/google/uuid"

	"joon/internal/domain"
)

// Clock is the production time source.
type Clock struct{}

// Now returns the current time.
func (Clock) Now() time.Time { return time.Now() }

// UUIDGenerator produces random UUIDv4 task identifiers.
type UUIDGenerator struct{}

// NewID returns a new task id.
func (UUIDGenerator) NewID() domain.TaskID { return domain.TaskID(uuid.NewString()) }
