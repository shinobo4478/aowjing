// Package server wires the HTTP router and its dependencies.
package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/auth"
	"github.com/shinobo4478/aowjing/backend/internal/channels"
	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/config"
	"github.com/shinobo4478/aowjing/backend/internal/codefilms"
	"github.com/shinobo4478/aowjing/backend/internal/credits"
	"github.com/shinobo4478/aowjing/backend/internal/dashboard"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/generations"
	"github.com/shinobo4478/aowjing/backend/internal/images"
	"github.com/shinobo4478/aowjing/backend/internal/keyframes"
	"github.com/shinobo4478/aowjing/backend/internal/products"
	"github.com/shinobo4478/aowjing/backend/internal/profiles"
	"github.com/shinobo4478/aowjing/backend/internal/prompttemplates"
	"github.com/shinobo4478/aowjing/backend/internal/queue"
	"github.com/shinobo4478/aowjing/backend/internal/scriptwriter"
	"github.com/shinobo4478/aowjing/backend/internal/settings"
	"github.com/shinobo4478/aowjing/backend/internal/videos"
	"github.com/shinobo4478/aowjing/backend/internal/voice"
	"github.com/shinobo4478/aowjing/backend/internal/workflows"
	"github.com/shinobo4478/aowjing/backend/internal/youtube"
)

// Server holds the shared dependencies handlers need.
type Server struct {
	db *pgxpool.Pool
	q  *sqlc.Queries
	// live remembers fal's current model prices for /studio/pricing.
	live livePrices
}

// New builds the HTTP handler for the API, with middleware and routes mounted.
func New(db *pgxpool.Pool, cfg config.Config, q *queue.Client) http.Handler {
	queries := sqlc.New(db)
	// Finished clips are copied here (folder and days come from Settings, else the environment).
	clips := clipstore.NewDisk(cfg.ClipStoreDir, generations.SettingReader(queries))
	s := &Server{db: db, q: queries}
	authr := auth.New(queries, cfg.AdminUsername, cfg.AdminPassword, cfg.CookieSecure)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(cors(cfg))

	// Public.
	r.Get("/healthz", s.handleHealth)
	r.Mount("/auth", authr.Routes())

	// Everything below requires a valid session.
	r.Group(func(r chi.Router) {
		r.Use(authr.Middleware)
		r.Mount("/profiles", profiles.NewHandler(queries).Routes())
		r.Mount("/channels", channels.NewHandler(queries).Routes())
		r.Mount("/prompt-templates", prompttemplates.NewHandler(queries).Routes())
		r.Mount("/settings", settings.NewHandler(queries, clips).Routes())
		r.Get("/studio/pricing", s.handleStudioPricing)
		r.Mount("/credits", credits.NewHandler(queries).Routes())
		r.Mount("/dashboard", dashboard.NewHandler(queries).Routes())
		r.Mount("/images", images.NewHandler(queries).Routes())
		r.Mount("/videos", videos.NewHandler(db, queries, q, scriptwriter.New(queries, cfg.FakeFal), cfg.FakeFal).Routes())
		// POST only enqueues; cmd/worker makes the pictures.
		r.Mount("/keyframes", keyframes.NewHandler(queries, q).Routes())
		// The steps after a draft (cast, scene, shot pictures): stores the workflow and proposes.
		r.Mount("/workflows", workflows.NewHandler(queries, scriptwriter.New(queries, cfg.FakeFal)).Routes())
		r.Mount("/products", products.NewHandler(queries).Routes())
		// Thai voice samples: the owner listens to candidates before choosing one.
		r.Mount("/voice", voice.NewHandler(queries, cfg.FakeFal).Routes())
		r.Mount("/placements", products.NewPlacementHandler(db, queries).Routes())

		// POST only enqueues; cmd/worker runs the generation.
		r.Mount("/generations", generations.NewHandler(queries, q, clips).Routes())

		// Finished films made outside the app (Lemo-Opuscar): import, play, post; a rebuild is enqueued for cmd/worker.
		r.Mount("/code-films", codefilms.NewHandler(queries, clips).WithQueue(q).Routes())

		// OAuth connect + (later) publish for one platform: YouTube.
		r.Mount("/youtube", youtube.NewHandler(queries, cfg).Routes())
	})

	return r
}

// cors adds CORS headers for the single-page frontend and short-circuits
// preflight requests. The allowed origin comes from CORS_ORIGIN (default
// http://localhost:3000). Credentials are allowed so the session cookie flows;
// that rules out the "*" wildcard, so a concrete origin is always echoed.
func cors(cfg config.Config) func(http.Handler) http.Handler {
	origin := cfg.CORSOrigin
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
