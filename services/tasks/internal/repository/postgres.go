package repository

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/lib/pq" // драйвер регистрируется через init()

	"github.com/omnikk/pz5/services/tasks/internal/service"
)

type PostgresRepo struct {
	db *sql.DB
}

// NewPostgres открывает соединение и проверяет его пингом.
// На вход — готовый DSN (формат см. в main.go).
func NewPostgres(dsn string) (*PostgresRepo, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("sql.Open: %w", err)
	}

	// до первого реального запроса соединение не проверяется — пингуем сами
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetMaxOpenConns(10)

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("db.Ping: %w", err)
	}
	return &PostgresRepo{db: db}, nil
}

func (r *PostgresRepo) Close() error {
	return r.db.Close()
}

// ----- CRUD -----

func (r *PostgresRepo) Create(t service.Task) (service.Task, error) {
	var dueDate any
	if t.DueDate == "" {
		dueDate = nil
	} else {
		dueDate = t.DueDate
	}

	const q = `
		INSERT INTO tasks (id, title, description, due_date, done)
		VALUES ($1, $2, $3, $4::date, $5)
		RETURNING id, title, description, COALESCE(due_date::text, ''), done`

	var out service.Task
	err := r.db.QueryRow(q, t.ID, t.Title, t.Description, dueDate, t.Done).
		Scan(&out.ID, &out.Title, &out.Description, &out.DueDate, &out.Done)
	if err != nil {
		return service.Task{}, fmt.Errorf("insert task: %w", err)
	}
	return out, nil
}

func (r *PostgresRepo) List() ([]service.Task, error) {
	const q = `
		SELECT id, title, description, COALESCE(due_date::text, ''), done
		FROM tasks
		ORDER BY created_at`

	rows, err := r.db.Query(q)
	if err != nil {
		return nil, fmt.Errorf("select tasks: %w", err)
	}
	defer rows.Close()

	return scanTasks(rows)
}

func (r *PostgresRepo) Get(id string) (service.Task, bool, error) {
	const q = `
		SELECT id, title, description, COALESCE(due_date::text, ''), done
		FROM tasks WHERE id = $1`

	var t service.Task
	err := r.db.QueryRow(q, id).
		Scan(&t.ID, &t.Title, &t.Description, &t.DueDate, &t.Done)
	if err == sql.ErrNoRows {
		return service.Task{}, false, nil
	}
	if err != nil {
		return service.Task{}, false, fmt.Errorf("get task: %w", err)
	}
	return t, true, nil
}

func (r *PostgresRepo) Update(id string, title *string, done *bool) (service.Task, bool, error) {
	// COALESCE($1, title) — если title == nil, оставляем старое значение.
	// Это позволяет обновлять выборочно одним запросом.
	const q = `
		UPDATE tasks
		SET title = COALESCE($2, title),
		    done  = COALESCE($3, done),
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, title, description, COALESCE(due_date::text, ''), done`

	var t service.Task
	err := r.db.QueryRow(q, id, title, done).
		Scan(&t.ID, &t.Title, &t.Description, &t.DueDate, &t.Done)
	if err == sql.ErrNoRows {
		return service.Task{}, false, nil
	}
	if err != nil {
		return service.Task{}, false, fmt.Errorf("update task: %w", err)
	}
	return t, true, nil
}

func (r *PostgresRepo) Delete(id string) (bool, error) {
	res, err := r.db.Exec(`DELETE FROM tasks WHERE id = $1`, id)
	if err != nil {
		return false, fmt.Errorf("delete task: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ----- Search: безопасный и уязвимый -----

// Search — параметризованный запрос. Ввод пользователя НЕ интерпретируется
// как часть SQL: драйвер передаёт его как значение параметра.
func (r *PostgresRepo) Search(title string) ([]service.Task, error) {
	const q = `
		SELECT id, title, description, COALESCE(due_date::text, ''), done
		FROM tasks WHERE title = $1`

	rows, err := r.db.Query(q, title)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer rows.Close()
	return scanTasks(rows)
}

// SearchVulnerable — НАМЕРЕННО уязвимая реализация для демонстрации.
// Конкатенация ввода пользователя с SQL = классическая SQL-инъекция.
// Пейлоад `' OR '1'='1` превратит запрос в:
//
//	SELECT ... WHERE title = '' OR '1'='1'
//
// и вернёт ВСЕ строки.
func (r *PostgresRepo) SearchVulnerable(title string) ([]service.Task, error) {
	q := "SELECT id, title, description, COALESCE(due_date::text, ''), done " +
		"FROM tasks WHERE title = '" + title + "'"

	rows, err := r.db.Query(q)
	if err != nil {
		return nil, fmt.Errorf("vulnerable search: %w", err)
	}
	defer rows.Close()
	return scanTasks(rows)
}

// scanTasks — общий помощник для строк-результатов.
func scanTasks(rows *sql.Rows) ([]service.Task, error) {
	result := make([]service.Task, 0)
	for rows.Next() {
		var t service.Task
		if err := rows.Scan(&t.ID, &t.Title, &t.Description, &t.DueDate, &t.Done); err != nil {
			return nil, fmt.Errorf("scan: %w", err)
		}
		result = append(result, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows: %w", err)
	}
	return result, nil
}
