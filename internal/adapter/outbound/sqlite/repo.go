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

const taskColumns = "id, title, done, version, created_at, updated_at"

// Create inserts a new task.
func (r *Repo) Create(ctx context.Context, task *domain.Task) error {
	const q = `INSERT INTO tasks (id, title, done, version, created_at, updated_at)
	           VALUES (?, ?, ?, ?, ?, ?)`
	_, err := r.writer.ExecContext(ctx, q,
		string(task.ID),
		task.Title.String(),
		boolToInt(task.Done),
		int64(task.Version),
		formatTime(task.CreatedAt),
		formatTime(task.UpdatedAt),
	)
	if err != nil {
		return fmt.Errorf("insert task: %w", err)
	}
	return nil
}

// List returns tasks matching the filter, ordered by done then recency.
func (r *Repo) List(ctx context.Context, filter domain.TaskFilter) ([]domain.Task, error) {
	q := "SELECT " + taskColumns + " FROM tasks"
	switch filter {
	case domain.FilterActive:
		q += " WHERE done = 0"
	case domain.FilterDone:
		q += " WHERE done = 1"
	}
	q += " ORDER BY done ASC, created_at DESC"

	rows, err := r.reader.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("query tasks: %w", err)
	}
	defer rows.Close()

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

// Get returns a single task by id.
func (r *Repo) Get(ctx context.Context, id domain.TaskID) (domain.Task, error) {
	q := "SELECT " + taskColumns + " FROM tasks WHERE id = ?"
	task, err := scanTask(r.reader.QueryRowContext(ctx, q, string(id)))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Task{}, domain.ErrTaskNotFound
		}
		return domain.Task{}, err
	}
	return task, nil
}

// Update persists changes with optimistic locking on the task version.
func (r *Repo) Update(ctx context.Context, task *domain.Task) error {
	const q = `UPDATE tasks
	           SET title = ?, done = ?, version = version + 1, updated_at = ?
	           WHERE id = ? AND version = ?`
	res, err := r.writer.ExecContext(ctx, q,
		task.Title.String(),
		boolToInt(task.Done),
		formatTime(task.UpdatedAt),
		string(task.ID),
		int64(task.Version),
	)
	if err != nil {
		return fmt.Errorf("update task: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		exists, err := r.exists(ctx, task.ID)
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

// Delete removes a task by id.
func (r *Repo) Delete(ctx context.Context, id domain.TaskID) error {
	res, err := r.writer.ExecContext(ctx, `DELETE FROM tasks WHERE id = ?`, string(id))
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

func (r *Repo) exists(ctx context.Context, id domain.TaskID) (bool, error) {
	var one int
	err := r.reader.QueryRowContext(ctx, `SELECT 1 FROM tasks WHERE id = ?`, string(id)).Scan(&one)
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
		id, title, createdAt, updatedAt string
		done                            int
		version                         int64
	)
	if err := row.Scan(&id, &title, &done, &version, &createdAt, &updatedAt); err != nil {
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
		Title:     titleVO,
		Done:      done != 0,
		Version:   uint64(version),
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
