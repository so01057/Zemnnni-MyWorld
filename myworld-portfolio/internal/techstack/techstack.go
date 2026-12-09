// Package techstack serves the public tech stack list (GET /api/v1/tech-stacks) and fills it
// with the starting rows on an empty database.
//
// Java counterpart: com.zemnnni.portfolio.domain.techstack.
package techstack

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// MaxSearchResults caps a name search. The full list without a keyword is master data and
// has no cap.
const MaxSearchResults = 50

// Response matches the Java TechStackResponse.
type Response struct {
	ID       string  `json:"id"`
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	Category *string `json:"category"`
}

// Repository reads and seeds pf_tech_stacks.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// List returns the stacks in use whose name contains keyword (any case), by category and name.
// An empty keyword returns all of them. limit 0 means no limit.
func (r *Repository) List(ctx context.Context, keyword string, limit int) ([]Response, error) {
	sql := `SELECT id, code, name, category FROM pf_tech_stacks WHERE use_yn = 'Y'`
	args := []any{}
	if keyword != "" {
		sql += ` AND name ILIKE $1 ESCAPE '\'`
		args = append(args, "%"+escapeLike(keyword)+"%")
	}
	sql += ` ORDER BY category, name`
	if limit > 0 {
		sql += ` LIMIT ` + strconv.Itoa(limit)
	}
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Response, error) {
		var x Response
		err := row.Scan(&x.ID, &x.Code, &x.Name, &x.Category)
		return x, err
	})
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// SeedIfEmpty inserts the starting stacks when the table has no rows, like the Java
// TechStackInitializer. It returns how many rows it inserted.
func (r *Repository) SeedIfEmpty(ctx context.Context) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `LOCK TABLE pf_tech_stacks IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pf_tech_stacks)`).Scan(&exists); err != nil || exists {
			return err
		}
		for _, s := range seed {
			if _, err := tx.Exec(ctx, `INSERT INTO pf_tech_stacks (id, code, name, category, use_yn) VALUES ($1, $2, $3, $4, 'Y')`,
				ids.NewULID(), s[0], s[1], s[2]); err != nil {
				return err
			}
		}
		n = len(seed)
		return nil
	})
	if n > 0 {
		slog.InfoContext(ctx, "[SeedIfEmpty] 기술 스택 초기 데이터 삽입", "rows", n)
	}
	return n, err
}

// Service applies the search cap.
type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) List(ctx context.Context, keyword string) ([]Response, error) {
	keyword = strings.TrimSpace(keyword)
	limit := 0
	if keyword != "" {
		limit = MaxSearchResults
	}
	out, err := s.repo.List(ctx, keyword, limit)
	if out == nil {
		out = []Response{}
	}
	return out, err
}

// Handler serves the tech stack API.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.Get("/api/v1/tech-stacks", func(w http.ResponseWriter, r *http.Request) {
		out, err := h.svc.List(r.Context(), r.URL.Query().Get("keyword"))
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		response.OK(w, out)
	})
}

// seed is code, name, category.
var seed = [][3]string{
	{"react", "React", "Frontend"}, {"vue", "Vue.js", "Frontend"}, {"nextjs", "Next.js", "Frontend"},
	{"angular", "Angular", "Frontend"}, {"typescript", "TypeScript", "Frontend"}, {"javascript", "JavaScript", "Frontend"},
	{"html-css", "HTML/CSS", "Frontend"}, {"tailwindcss", "Tailwind CSS", "Frontend"}, {"vite", "Vite", "Frontend"},
	{"svelte", "Svelte", "Frontend"},
	{"spring-boot", "Spring Boot", "Backend"}, {"nodejs", "Node.js", "Backend"}, {"express", "Express", "Backend"},
	{"nestjs", "NestJS", "Backend"}, {"fastapi", "FastAPI", "Backend"}, {"django", "Django", "Backend"},
	{"flask", "Flask", "Backend"}, {"java", "Java", "Backend"}, {"kotlin", "Kotlin", "Backend"},
	{"python", "Python", "Backend"}, {"go", "Go", "Backend"}, {"rust", "Rust", "Backend"},
	{"graphql", "GraphQL", "Backend"}, {"grpc", "gRPC", "Backend"},
	{"postgresql", "PostgreSQL", "Database"}, {"mysql", "MySQL", "Database"}, {"mariadb", "MariaDB", "Database"},
	{"mongodb", "MongoDB", "Database"}, {"redis", "Redis", "Database"}, {"oracle", "Oracle", "Database"},
	{"elasticsearch", "Elasticsearch", "Database"}, {"sqlite", "SQLite", "Database"},
	{"docker", "Docker", "DevOps"}, {"kubernetes", "Kubernetes", "DevOps"}, {"jenkins", "Jenkins", "DevOps"},
	{"github-actions", "GitHub Actions", "DevOps"}, {"aws", "AWS", "DevOps"}, {"azure", "Azure", "DevOps"},
	{"gcp", "GCP", "DevOps"}, {"terraform", "Terraform", "DevOps"}, {"nginx", "Nginx", "DevOps"},
	{"linux", "Linux", "DevOps"},
	{"git", "Git", "Tool"}, {"kafka", "Kafka", "Tool"}, {"rabbitmq", "RabbitMQ", "Tool"},
	{"jira", "Jira", "Tool"}, {"figma", "Figma", "Tool"},
	{"react-native", "React Native", "Mobile"}, {"flutter", "Flutter", "Mobile"}, {"swift", "Swift (iOS)", "Mobile"},
	{"android-kotlin", "Android (Kotlin)", "Mobile"},
}
