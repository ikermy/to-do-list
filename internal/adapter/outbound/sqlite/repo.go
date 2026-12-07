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

const taskColumns = "id, user_id, title, done, version, created_at, updated_at, due_at, notify_telegram"

// dueTimeLayout is a fixed-width UTC layout so due_at values can be compared
// lexicographically in SQL regardless of fractional-second precision.
const dueTimeLayout = "2006-01-02T15:04:05.000000000Z"

// Create inserts a new task for task.UserID.
func (r *Repo) Create(ctx context.Context, task *domain.Task) error {
	const q = `INSERT INTO tasks (id, user_id, title, done, version, created_at, updated_at, due_at, notify_telegram)
	           VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := r.writer.ExecContext(ctx, q,
		string(task.ID),
		string(task.UserID),
		task.Title.String(),
		boolToInt(task.Done),
		task.Version,
		formatTime(task.CreatedAt),
		formatTime(task.UpdatedAt),
		optionalDueTime(task.DueAt),
		boolToInt(task.NotifyTelegram),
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

// UpdateSchedule persists the deadline/notification flag and clears any previous
// reminder delivery so a changed schedule can notify again.
func (r *Repo) UpdateSchedule(ctx context.Context, task *domain.Task) error {
	const q = `UPDATE tasks
	           SET due_at = ?, notify_telegram = ?, reminder_sent_at = NULL,
	               version = version + 1, updated_at = ?
	           WHERE id = ? AND user_id = ? AND version = ?`
	res, err := r.writer.ExecContext(ctx, q,
		optionalDueTime(task.DueAt),
		boolToInt(task.NotifyTelegram),
		formatTime(task.UpdatedAt),
		string(task.ID),
		string(task.UserID),
		task.Version,
	)
	if err != nil {
		return fmt.Errorf("update task schedule: %w", err)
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
		dueAt                                   sql.NullString
		done, notifyTelegram                    int
		version                                 int64
	)
	if err := row.Scan(&id, &userID, &title, &done, &version, &createdAt, &updatedAt, &dueAt, &notifyTelegram); err != nil {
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

	var due *time.Time
	if dueAt.Valid && dueAt.String != "" {
		parsed, err := time.Parse(time.RFC3339Nano, dueAt.String)
		if err != nil {
			return domain.Task{}, fmt.Errorf("parse due_at: %w", err)
		}
		due = &parsed
	}

	return domain.Task{
		ID:             domain.TaskID(id),
		UserID:         domain.UserID(userID),
		Title:          titleVO,
		Done:           done != 0,
		Version:        version,
		CreatedAt:      created,
		UpdatedAt:      updated,
		DueAt:          due,
		NotifyTelegram: notifyTelegram != 0,
	}, nil
}

// ListDueReminders returns pending reminders for tasks whose deadline has passed
// and whose owner has notifications connected and enabled.
func (r *Repo) ListDueReminders(ctx context.Context, now time.Time, limit int) ([]domain.DueReminder, error) {
	const q = `SELECT t.id, t.user_id, t.title, t.due_at, u.telegram_chat_id
	           FROM tasks t
	           JOIN users u ON u.id = t.user_id
	           WHERE t.done = 0
	             AND t.due_at IS NOT NULL
	             AND t.notify_telegram = 1
	             AND t.reminder_sent_at IS NULL
	             AND t.due_at <= ?
	             AND u.notifications_enabled = 1
	             AND u.telegram_chat_id <> 0
	           ORDER BY t.due_at ASC
	           LIMIT ?`
	rows, err := r.reader.QueryContext(ctx, q, now.UTC().Format(dueTimeLayout), limit)
	if err != nil {
		return nil, fmt.Errorf("query due reminders: %w", err)
	}
	defer func() { _ = rows.Close() }()

	reminders := make([]domain.DueReminder, 0)
	for rows.Next() {
		var (
			id, userID, title, dueAt string
			chatID                   int64
		)
		if err := rows.Scan(&id, &userID, &title, &dueAt, &chatID); err != nil {
			return nil, fmt.Errorf("scan due reminder: %w", err)
		}
		titleVO, err := domain.NewTaskTitle(title)
		if err != nil {
			return nil, fmt.Errorf("corrupt task title %q: %w", title, err)
		}
		due, err := time.Parse(time.RFC3339Nano, dueAt)
		if err != nil {
			return nil, fmt.Errorf("parse due_at: %w", err)
		}
		reminders = append(reminders, domain.DueReminder{
			TaskID: domain.TaskID(id),
			UserID: domain.UserID(userID),
			Title:  titleVO,
			DueAt:  due,
			ChatID: chatID,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate due reminders: %w", err)
	}
	return reminders, nil
}

// MarkReminderSent records a delivered reminder; repeated calls are no-ops.
func (r *Repo) MarkReminderSent(ctx context.Context, id domain.TaskID, at time.Time) error {
	_, err := r.writer.ExecContext(ctx,
		`UPDATE tasks SET reminder_sent_at = ? WHERE id = ? AND reminder_sent_at IS NULL`,
		formatTime(at), string(id))
	if err != nil {
		return fmt.Errorf("mark reminder sent: %w", err)
	}
	return nil
}

func optionalDueTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(dueTimeLayout)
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
