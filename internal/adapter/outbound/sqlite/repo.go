package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"joon/internal/domain"
)

// Repo implements domain.TaskRepository backed by SQLite. Writes go through the
// single-connection writer pool; reads use the wider reader pool.
type Repo struct {
	writer *sql.DB
	reader *sql.DB
}

// NewRepo constructs a Repo from the split pools.
func NewRepo(db *DB) *Repo {
	return &Repo{writer: db.Writer, reader: db.Reader}
}

const taskColumns = "id, user_id, title, done, version, created_at, updated_at"

// Create inserts a new task for task.UserID.
func (r *Repo) Create(ctx context.Context, task *domain.Task) error {
	const q = `INSERT INTO tasks (id, user_id, title, done, version, created_at, updated_at)
	           VALUES (?, ?, ?, ?, ?, ?, ?)`
	_, err := r.writer.ExecContext(ctx, q,
		string(task.ID),
		string(task.UserID),
		task.Title.String(),
		boolToInt(task.Done),
		task.Version,
		formatTime(task.CreatedAt),
		formatTime(task.UpdatedAt),
	)
	if err != nil {
		return fmt.Errorf("insert task: %w", err)
	}
	return nil
}

// List returns the user's tasks matching the filter, ordered by done then recency.
func (r *Repo) List(ctx context.Context, userID domain.UserID, filter domain.TaskFilter) ([]domain.Task, error) {
	q := "SELECT " + taskColumns + " FROM tasks WHERE user_id = ?"
	switch filter {
	case domain.FilterActive:
		q += " AND done = 0"
	case domain.FilterDone:
		q += " AND done = 1"
	}
	q += " ORDER BY done ASC, created_at DESC"

	rows, err := r.reader.QueryContext(ctx, q, string(userID))
	if err != nil {
		return nil, fmt.Errorf("query tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	tasks := make([]domain.Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}
	return tasks, nil
}

// Get returns a single task that belongs to userID.
func (r *Repo) Get(ctx context.Context, userID domain.UserID, id domain.TaskID) (domain.Task, error) {
	q := "SELECT " + taskColumns + " FROM tasks WHERE id = ? AND user_id = ?"
	task, err := scanTask(r.reader.QueryRowContext(ctx, q, string(id), string(userID)))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Task{}, domain.ErrTaskNotFound
		}
		return domain.Task{}, err
	}
	return task, nil
}

// Update persists changes with optimistic locking, scoped to the task owner.
func (r *Repo) Update(ctx context.Context, task *domain.Task) error {
	const q = `UPDATE tasks
	           SET title = ?, done = ?, version = version + 1, updated_at = ?
	           WHERE id = ? AND user_id = ? AND version = ?`
	res, err := r.writer.ExecContext(ctx, q,
		task.Title.String(),
		boolToInt(task.Done),
		formatTime(task.UpdatedAt),
		string(task.ID),
		string(task.UserID),
		task.Version,
	)
	if err != nil {
		return fmt.Errorf("update task: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		exists, err := r.exists(ctx, task.UserID, task.ID)
		if err != nil {
			return err
		}
		if !exists {
			return domain.ErrTaskNotFound
		}
		return domain.ErrVersionConflict
	}
	task.Version++
	return nil
}

// Delete removes a task owned by userID.
func (r *Repo) Delete(ctx context.Context, userID domain.UserID, id domain.TaskID) error {
	res, err := r.writer.ExecContext(ctx,
		`DELETE FROM tasks WHERE id = ? AND user_id = ?`, string(id), string(userID))
	if err != nil {
		return fmt.Errorf("delete task: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		return domain.ErrTaskNotFound
	}
	return nil
}

func (r *Repo) exists(ctx context.Context, userID domain.UserID, id domain.TaskID) (bool, error) {
	var one int
	err := r.reader.QueryRowContext(ctx,
		`SELECT 1 FROM tasks WHERE id = ? AND user_id = ?`, string(id), string(userID)).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check existence: %w", err)
	}
	return true, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTask(row rowScanner) (domain.Task, error) {
	var (
		id, userID, title, createdAt, updatedAt string
		done                                    int
		version                                 int64
	)
	if err := row.Scan(&id, &userID, &title, &done, &version, &createdAt, &updatedAt); err != nil {
		return domain.Task{}, err
	}

	titleVO, err := domain.NewTaskTitle(title)
	if err != nil {
		return domain.Task{}, fmt.Errorf("corrupt task title %q: %w", title, err)
	}
	created, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return domain.Task{}, fmt.Errorf("parse created_at: %w", err)
	}
	updated, err := time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return domain.Task{}, fmt.Errorf("parse updated_at: %w", err)
	}

	return domain.Task{
		ID:        domain.TaskID(id),
		UserID:    domain.UserID(userID),
		Title:     titleVO,
		Done:      done != 0,
		Version:   version,
		CreatedAt: created,
		UpdatedAt: updated,
	}, nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
