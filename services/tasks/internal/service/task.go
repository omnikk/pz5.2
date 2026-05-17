package service

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Task struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	DueDate     string `json:"due_date"`
	Done        bool   `json:"done"`
}

// Repo — узкий интерфейс хранилища, который нужен сервисному слою.
// Объявлен ЗДЕСЬ (а не импортирован из repository), чтобы избежать
// циклической зависимости: repository уже импортирует service.Task.
type Repo interface {
	Create(t Task) (Task, error)
	List() ([]Task, error)
	Get(id string) (Task, bool, error)
	Update(id string, title *string, done *bool) (Task, bool, error)
	Delete(id string) (bool, error)
	Search(title string) ([]Task, error)
	SearchVulnerable(title string) ([]Task, error)
}

type TaskService struct {
	repo Repo
}

func New(repo Repo) *TaskService {
	return &TaskService{repo: repo}
}

func (s *TaskService) generateID() string {
	// uuid читаемый — но укоротим до формата t_xxxxxxxx_timestamp,
	// чтобы не плодить длинных строк в логах
	return fmt.Sprintf("t_%s_%d", uuid.NewString()[:8], time.Now().Unix())
}

func (s *TaskService) Create(title, description, dueDate string) (Task, error) {
	t := Task{
		ID:          s.generateID(),
		Title:       title,
		Description: description,
		DueDate:     dueDate,
		Done:        false,
	}
	return s.repo.Create(t)
}

func (s *TaskService) List() ([]Task, error) {
	return s.repo.List()
}

func (s *TaskService) Get(id string) (Task, bool, error) {
	return s.repo.Get(id)
}

func (s *TaskService) Update(id string, title *string, done *bool) (Task, bool, error) {
	return s.repo.Update(id, title, done)
}

func (s *TaskService) Delete(id string) (bool, error) {
	return s.repo.Delete(id)
}

func (s *TaskService) Search(title string) ([]Task, error) {
	return s.repo.Search(title)
}

func (s *TaskService) SearchVulnerable(title string) ([]Task, error) {
	return s.repo.SearchVulnerable(title)
}
