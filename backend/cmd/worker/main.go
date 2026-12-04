// Command worker consumes the generation job queue.
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hibiken/asynq"

	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/codefilms"
	"github.com/shinobo4478/aowjing/backend/internal/config"
	"github.com/shinobo4478/aowjing/backend/internal/database"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/generations"
	"github.com/shinobo4478/aowjing/backend/internal/keyframes"
	"github.com/shinobo4478/aowjing/backend/internal/queue"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	config.LoadDotEnv(".env")

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	log.Println("connected to database")

	queries := sqlc.New(db)
	clips := clipstore.NewDisk(cfg.ClipStoreDir, generations.SettingReader(queries))
	runner := generations.NewRunner(queries, cfg.FakeFal, clips)
	keyframeRunner := keyframes.NewRunner(queries, cfg.FakeFal)
	filmBuilder := codefilms.NewBuilder(queries, clips)
	// A build this worker was running when it stopped will never finish: say so on the film.
	if n, err := filmBuilder.FailInterrupted(ctx); err != nil {
		log.Printf("code film builds: %v", err)
	} else if n > 0 {
		log.Printf("code film builds: marked %d interrupted build(s) failed", n)
	}
	if n, err := filmBuilder.FailInterruptedEdits(ctx); err != nil {
		log.Printf("code film edits: %v", err)
	} else if n > 0 {
		log.Printf("code film edits: marked %d interrupted edit(s) failed", n)
	}

	mux := asynq.NewServeMux()
	mux.HandleFunc(queue.TaskKeyframeRun, func(ctx context.Context, t *asynq.Task) error {
		var p queue.KeyframeRunPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return asynq.SkipRetry
		}
		return keyframeRunner.Run(ctx, p.KeyframeID)
	})
	mux.HandleFunc(queue.TaskCodeFilmBuild, func(ctx context.Context, t *asynq.Task) error {
		var p queue.CodeFilmBuildPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return asynq.SkipRetry
		}
		return filmBuilder.Run(ctx, p.FilmID, p.Voice)
	})
	mux.HandleFunc(queue.TaskCodeFilmEdit, func(ctx context.Context, t *asynq.Task) error {
		var p queue.CodeFilmEditPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return asynq.SkipRetry
		}
		return filmBuilder.RunEdit(ctx, p.EditID)
	})
	mux.HandleFunc(queue.TaskGenerationRun, func(ctx context.Context, t *asynq.Task) error {
		var p queue.GenerationRunPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			// A malformed payload will never succeed — don't retry.
			return asynq.SkipRetry
		}
		return runner.Run(ctx, p.GenerationID)
	})

	// Delete the files whose time is up: now, then every 6 hours.
	go func() {
		t := time.NewTicker(6 * time.Hour)
		defer t.Stop()
		for {
			if n, err := generations.ExpireStoredClips(ctx, queries, clips); err != nil {
				log.Printf("clip expiry: %v", err)
			} else if n > 0 {
				log.Printf("clip expiry: removed %d stored clip(s)", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()

	srv := asynq.NewServer(
		asynq.RedisClientOpt{Addr: cfg.RedisAddr},
		asynq.Config{Concurrency: 5},
	)

	log.Printf("worker listening on redis %s", cfg.RedisAddr)
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Run(mux) }()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Println("shutdown signal received")
		srv.Shutdown()
		return nil
	}
}
