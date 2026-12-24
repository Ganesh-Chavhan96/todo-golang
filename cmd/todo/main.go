// Command todo runs the todo service: the public REST API, which gets user
// details from the auth service over gRPC. "todo healthcheck" checks a running
// service.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	stdlog "log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"syscall"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/config"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/cursor"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/health"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/otel"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/valkeyx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/authclient"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/service"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store/migrations"
	httptransport "github.com/Ganesh-Chavhan96/todo-golang/internal/todo/transport/http"
)

const (
	serviceName        = "todo"
	healthcheckTimeout = 2 * time.Second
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
		return healthcheck(ctx, getenv)
	}
	return fmt.Errorf("unknown arguments %q; use no argument or healthcheck", args)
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
	server := httpx.NewServer(cfg.HTTPAddr, handler)
	server.ErrorLog = serverErrorLog(logger)

	logger.Info("starting", "http_addr", cfg.HTTPAddr, "auth_grpc_addr", cfg.AuthGRPCAddr)
	err = httpx.Run(ctx, server, cfg.ShutdownTimeout)
	logger.Info("stopped")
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

	svc, err := service.New(service.Deps{
		Store:  store.New(db),
		Users:  users,
		Cursor: codec,
		Logger: logger,
	})
	if err != nil {
		return nil, err
	}

	api, err := httptransport.NewHandler(endpoint.MakeEndpoints(svc), httptransport.Options{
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
		withOperations(api, telemetry.MetricsHandler(), health.SQLite(db.Write), health.Valkey(vk)),
		httpx.Config{Logger: logger, Meter: meter, TrustedProxies: cfg.TrustedProxies})
}

// withOperations serves the health and metrics endpoints, and passes every other
// path to api. They have their own mux, because a "/" pattern that leads to api
// would turn its 405 answers into 404.
func withOperations(api, metrics http.Handler, checks ...health.Check) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /healthz", health.Healthz())
	mux.Handle("GET /readyz", health.Readyz(checks...))
	mux.Handle("GET /metrics", metrics)
	operations := httpx.JSONErrors(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz", "/readyz", "/metrics":
			operations.ServeHTTP(w, r)
		default:
			api.ServeHTTP(w, r)
		}
	})
}

// healthcheck asks the service on this host whether it's alive. The container
// image has no shell or HTTP client, so the binary does it itself.
func healthcheck(ctx context.Context, getenv config.LookupFunc) error {
	addr, ok := getenv("HTTP_ADDR")
	if !ok || addr == "" {
		addr = ":8082"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("HTTP_ADDR: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, healthcheckTimeout)
	defer cancel()
	url := "http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("health check: %w", err)
	}
	// A transport of its own ignores the proxy variables.
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Do(req) // #nosec G704 -- the host is fixed; only the port is configured
	if err != nil {
		return fmt.Errorf("health check: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health check: status %d", resp.StatusCode)
	}
	return nil
}

// addresses matches an IPv4 address or a bracketed IPv6 address, with its port
// if it has one.
var addresses = regexp.MustCompile(`(\[[0-9A-Fa-f:.]+(%[^\]]*)?\]|\b\d{1,3}(\.\d{1,3}){3}\b)(:\d+)?`)

// serverErrorLog is the ErrorLog of the HTTP server. net/http puts the address
// of the client in the message, where the logger can't redact it, so it is
// removed here.
func serverErrorLog(logger *slog.Logger) *stdlog.Logger {
	return slog.NewLogLogger(withoutAddresses{logger.Handler()}, slog.LevelWarn)
}

type withoutAddresses struct{ slog.Handler }

// Handle implements slog.Handler.
func (h withoutAddresses) Handle(ctx context.Context, r slog.Record) error {
	r.Message = addresses.ReplaceAllString(r.Message, "[address]")
	return h.Handler.Handle(ctx, r)
}
