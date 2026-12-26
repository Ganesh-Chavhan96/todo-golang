// Command todo runs the todo service: the public REST API, which gets user
// details from the auth service over gRPC. It also publishes the outbox to the
// queue and builds the activity feed from it. "todo healthcheck" checks a
// running service, and "todo replay" publishes the sent events of the outbox
// again.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/config"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/cursor"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/health"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ops"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/otel"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqsx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/valkeyx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/authclient"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/consumer"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/purge"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/relay"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/service"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store/migrations"
	httptransport "github.com/Ganesh-Chavhan96/todo-golang/internal/todo/transport/http"
)

const (
	serviceName = "todo"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// A second signal during shutdown ends the process at once.
	context.AfterFunc(ctx, stop)
	err := run(ctx, os.Args[1:], os.LookupEnv, os.Stdout)
	stop()
	if err != nil {
		slog.Error("todo failed", "error", err.Error())
		os.Exit(1)
	}
}

// run runs the service until ctx is done, or the subcommand in args.
func run(ctx context.Context, args []string, getenv config.LookupFunc, stdout io.Writer) error {
	switch {
	case len(args) == 0:
		return serve(ctx, getenv, stdout)
	case len(args) == 1 && args[0] == "healthcheck":
		return ops.Healthcheck(ctx, getenv, config.DefaultTodoHTTPAddr)
	case len(args) == 1 && args[0] == "replay":
		return replay(ctx, getenv, stdout)
	}
	return fmt.Errorf("unknown arguments %q; use no argument, healthcheck or replay", args)
}

func serve(ctx context.Context, getenv config.LookupFunc, stdout io.Writer) (err error) {
	cfg, err := config.LoadTodo(getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logger := log.New(cfg.LogLevel, cfg.LogFormat, stdout, serviceName)
	slog.SetDefault(logger)

	telemetry, err := otel.Setup(ctx, otel.Options{Service: serviceName})
	if err != nil {
		return fmt.Errorf("set up telemetry: %w", err)
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()
		// The collector being away must not fail an otherwise clean stop.
		if err := telemetry.Shutdown(flushCtx); err != nil {
			logger.Warn("shut down telemetry", "error", err.Error())
		}
	}()

	db, err := sqlitex.Open(ctx, cfg.DBPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	if err := sqlitex.Migrate(ctx, db.Write, migrations.FS); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}

	vk, err := valkeyx.New(ctx, cfg.ValkeyAddr)
	if err != nil {
		return err
	}
	defer vk.Close()

	// It connects on the first call, so auth doesn't have to be up yet.
	users, err := authclient.New(cfg.AuthGRPCAddr, authclient.Config{
		Token:   cfg.InternalGRPCToken,
		Tracing: true,
		Logger:  logger,
	})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, users.Close()) }()

	// The counters that build makes have no context to inherit.
	handler, err := build(cfg, logger, telemetry, db, vk, users) //nolint:contextcheck
	if err != nil {
		return err
	}
	stopPurger, err := startPurger(ctx, cfg, logger, db)
	if err != nil {
		return err
	}
	defer stopPurger() // before db.Close
	// The gauges that it registers have no context to inherit.
	stopEvents, err := startEvents(ctx, cfg, logger, telemetry, db) //nolint:contextcheck
	if err != nil {
		return err
	}
	defer stopEvents() // after the requests have drained, and before db.Close

	server := httpx.NewServer(cfg.HTTPAddr, handler)
	server.ErrorLog = ops.ServerErrorLog(logger)

	logger.Info("starting", "http_addr", cfg.HTTPAddr, "auth_grpc_addr", cfg.AuthGRPCAddr)
	err = httpx.Run(ctx, server, cfg.ShutdownTimeout)
	logger.Info("stopped")
	return err
}

// startPurger purges expired trash in the background. The returned function
// stops it and waits until it has stopped.
func startPurger(ctx context.Context, cfg config.Todo, logger *slog.Logger, db *sqlitex.DB) (func(), error) {
	purger, err := purge.New(purge.Config{Store: store.New(db), Interval: cfg.TrashPurgeInterval, Logger: logger})
	if err != nil {
		return nil, err
	}
	return runInBackground(ctx, purger.Run), nil
}

// startEvents publishes the outbox and builds the activity feed in the
// background. The returned function stops the relay and then the consumer, and
// waits for each. They don't stop with ctx, so that they run while the requests
// in flight finish. The consumer stops handling what it has received
// SHUTDOWN_TIMEOUT after ctx is done, the deadline that the requests have too.
func startEvents(ctx context.Context, cfg config.Todo, logger *slog.Logger, telemetry *otel.Telemetry,
	db *sqlitex.DB,
) (func(), error) {
	queue, err := sqsx.New(ctx, sqsx.Options{Endpoint: cfg.SQSEndpointURL})
	if err != nil {
		return nil, err
	}
	st := store.New(db)
	outbox, err := relay.New(relay.Config{ //nolint:contextcheck // as for build
		Store: st, Sender: queue, QueueURL: cfg.SQSQueueURL, Interval: cfg.OutboxPollInterval,
		Logger: logger, Meter: telemetry.Meter(),
	})
	if err != nil {
		return nil, err
	}
	detached := context.WithoutCancel(ctx)
	drain, endDrain := context.WithCancel(detached)
	feed, err := consumer.New(consumer.Config{ //nolint:contextcheck // as for build
		Drain: drain,
		Queue: queue, QueueURL: cfg.SQSQueueURL, DeadLetterURL: cfg.SQSDeadLetterURL, Projection: st,
		Logger: logger, Meter: telemetry.Meter(),
	})
	if err != nil {
		endDrain()
		return nil, err
	}
	startDrain := func() { time.AfterFunc(cfg.ShutdownTimeout, endDrain) }
	stopWatching := context.AfterFunc(ctx, startDrain)
	stopRelay := runInBackground(detached, outbox.Run)
	stopConsumer := runInBackground(detached, feed.Run)
	return func() {
		// If ctx isn't done, the server failed and the deadline starts now.
		if stopWatching() {
			startDrain()
		}
		stopRelay()
		stopConsumer()
		endDrain()
	}, nil
}

// runInBackground runs run in the background. The returned function stops it and waits
// until it has stopped.
func runInBackground(ctx context.Context, run func(context.Context)) func() {
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { run(ctx) })
	return func() {
		cancel()
		wg.Wait()
	}
}

// replay publishes the sent events that the outbox still has again, for the
// consumer of the running service.
func replay(ctx context.Context, getenv config.LookupFunc, stdout io.Writer) (err error) {
	cfg, err := config.LoadTodo(getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logger := log.New(cfg.LogLevel, cfg.LogFormat, stdout, serviceName)
	db, err := sqlitex.Open(ctx, cfg.DBPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	queue, err := sqsx.New(ctx, sqsx.Options{Endpoint: cfg.SQSEndpointURL})
	if err != nil {
		return err
	}
	outbox, err := relay.New(relay.Config{Store: store.New(db), Sender: queue, QueueURL: cfg.SQSQueueURL, Logger: logger}) //nolint:contextcheck
	if err != nil {
		return err
	}
	n, err := outbox.Replay(ctx)
	logger.Info("replayed events", "count", n)
	return err
}

// build wires the service into its REST handler.
func build(cfg config.Todo, logger *slog.Logger, telemetry *otel.Telemetry, db *sqlitex.DB, vk *valkeyx.Client,
	users model.UserDirectory,
) (http.Handler, error) {
	pemBytes, err := os.ReadFile(cfg.JWTPublicKeyFile)
	if err != nil {
		return nil, fmt.Errorf("read JWT public key: %w", err)
	}
	publicKey, err := authn.LoadPublicKey(pemBytes)
	if err != nil {
		return nil, err
	}
	verifier, err := authn.NewVerifier(publicKey, authn.VerifierOptions{})
	if err != nil {
		return nil, err
	}
	codec, err := cursor.New(cfg.CursorKeys)
	if err != nil {
		return nil, err
	}

	meter := telemetry.Meter()
	hook, err := ratelimit.FailOpenHook(meter, logger, "api")
	if err != nil {
		return nil, err
	}

	st := store.New(db)
	projects, err := service.New(service.Deps{
		Store:  st,
		Users:  users,
		Cursor: codec,
		Logger: logger,
	})
	if err != nil {
		return nil, err
	}

	todos, err := service.NewTodoService(service.TodoDeps{Store: st, Projects: st, Cursor: codec})
	if err != nil {
		return nil, err
	}
	subtasks, err := service.NewSubtaskService(service.SubtaskDeps{Store: st, Cursor: codec})
	if err != nil {
		return nil, err
	}
	trash, err := service.NewTrashService(service.TrashDeps{Store: st, Projects: st, Cursor: codec})
	if err != nil {
		return nil, err
	}

	activity, err := service.NewActivityService(service.ActivityDeps{Store: st, Projects: st, Cursor: codec})
	if err != nil {
		return nil, err
	}

	api, err := httptransport.NewHandler(endpoint.Endpoints{
		Projects: endpoint.MakeProjectEndpoints(projects),
		Todos:    endpoint.MakeTodoEndpoints(todos),
		Subtasks: endpoint.MakeSubtaskEndpoints(subtasks),
		Trash:    endpoint.MakeTrashEndpoints(trash),
		Activity: endpoint.MakeActivityEndpoints(activity),
	}, httptransport.Options{
		Verifier:    verifier,
		Revocations: authn.NewValkeyRevocations(vk),
		APILimiter:  ratelimit.New(vk, ratelimit.OnFailOpen(hook)),
		RPS:         cfg.APIUserRPS,
		Burst:       cfg.APIUserBurst,
		Logger:      logger,
	})
	if err != nil {
		return nil, err
	}
	return httpx.Chain(
		ops.Handler(api, telemetry.MetricsHandler(), health.SQLite(db.Write), health.Valkey(vk)),
		httpx.Config{Logger: logger, Meter: meter, TrustedProxies: cfg.TrustedProxies})
}
