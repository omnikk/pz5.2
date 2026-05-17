package repository

import "github.com/omnikk/pz5/services/tasks/internal/service"

// TaskRepository — интерфейс хранилища задач.
// Сервисный слой работает только через него, поэтому реализацию
// (память, Postgres, что угодно) можно менять без правки бизнес-логики.
type TaskRepository interface {
	Create(t service.Task) (service.Task, error)
	List() ([]service.Task, error)
	Get(id string) (service.Task, bool, error)
	Update(id string, title *string, done *bool) (service.Task, bool, error)
	Delete(id string) (bool, error)

	// Search — безопасный поиск через параметризованный запрос.
	Search(title string) ([]service.Task, error)
	// SearchVulnerable — НАМЕРЕННО уязвимый метод для демонстрации SQL-инъекции.
	// В реальной системе так делать НЕЛЬЗЯ.
	SearchVulnerable(title string) ([]service.Task, error)
}
