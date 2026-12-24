// Command auth runs the auth service: the public REST API and the internal gRPC
// API. "auth healthcheck" checks a running service.
package main

import (
	"context"
	"crypto/ed25519"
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

	"google.golang.org/grpc"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/service"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/store"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/store/migrations"
	authgrpc "github.com/Ganesh-Chavhan96/todo-golang/internal/auth/transport/grpc"
	httptransport "github.com/Ganesh-Chavhan96/todo-golang/internal/auth/transport/http"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/config"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/health"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/otel"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/valkeyx"
)

const (
	serviceName        = "auth"
	healthcheckTimeout = 2 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// A second signal during shutdown ends the process at once.
	context.AfterFunc(ctx, stop)
	err := run(ctx, os.Args[1:], os.LookupEnv, os.Stdout)
	stop()
	if err != nil {
		slog.Error("auth failed", "error", err.Error())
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
	cfg, err := config.LoadAuth(getenv)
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

	// The counters that build makes have no context to inherit.
	handler, grpcServer, err := build(cfg, logger, telemetry, db, vk) //nolint:contextcheck
	if err != nil {
		return err
	}

	var listenConfig net.ListenConfig
	grpcListener, err := listenConfig.Listen(ctx, "tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("listen for gRPC: %w", err)
	}
	httpServer := httpx.NewServer(cfg.HTTPAddr, handler)
	httpServer.ErrorLog = serverErrorLog(logger)

	logger.Info("starting", "http_addr", cfg.HTTPAddr, "grpc_addr", grpcListener.Addr().String())

	// When one server stops, for whatever reason, the other one stops too.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	served := make(chan error, 2)
	go func() {
		served <- httpx.Run(ctx, httpServer, cfg.ShutdownTimeout)
		cancel()
	}()
	go func() {
		served <- authgrpc.Serve(ctx, grpcServer, grpcListener, cfg.ShutdownTimeout)
		cancel()
	}()
	err = errors.Join(<-served, <-served)
	logger.Info("stopped")
	return err
}

// build wires the service into its REST handler and gRPC server.
func build(cfg config.Auth, logger *slog.Logger, telemetry *otel.Telemetry, db *sqlitex.DB, vk *valkeyx.Client,
) (http.Handler, *grpc.Server, error) {
	pemBytes, err := os.ReadFile(cfg.JWTPrivateKeyFile)
	if err != nil {
		return nil, nil, fmt.Errorf("read JWT private key: %w", err)
	}
	privateKey, err := authn.LoadPrivateKey(pemBytes)
	if err != nil {
		return nil, nil, err
	}
	publicKey, ok := privateKey.Public().(ed25519.PublicKey)
	if !ok {
		return nil, nil, errors.New("JWT private key has no Ed25519 public key")
	}
	signer, err := authn.NewSigner(privateKey, authn.SignerOptions{TTL: cfg.AccessTokenTTL})
	if err != nil {
		return nil, nil, err
	}
	verifier, err := authn.NewVerifier(publicKey, authn.VerifierOptions{})
	if err != nil {
		return nil, nil, err
	}
	revocations := authn.NewValkeyRevocations(vk)

	meter := telemetry.Meter()
	limiter := func(name string) (*ratelimit.Limiter, error) {
		hook, err := ratelimit.FailOpenHook(meter, logger, name)
		if err != nil {
			return nil, err
		}
		return ratelimit.New(vk, ratelimit.OnFailOpen(hook)), nil
	}
	loginLimiter, err := limiter("login")
	if err != nil {
		return nil, nil, err
	}
	apiLimiter, err := limiter("api")
	if err != nil {
		return nil, nil, err
	}

	svc, err := service.New(service.Deps{
		Store:           store.New(db),
		Signer:          signer,
		PublicKey:       publicKey,
		Revoker:         revocations,
		Limiter:         loginLimiter,
		LoginAcctPerMin: cfg.LoginAcctPerMin,
		LoginIPPerMin:   cfg.LoginIPPerMin,
		RefreshTTL:      cfg.RefreshTokenTTL,
		Logger:          logger,
	})
	if err != nil {
		return nil, nil, err
	}

	api, err := httptransport.NewHandler(endpoint.MakeAuthEndpoints(svc), httptransport.Options{
		Verifier:    verifier,
		Revocations: revocations,
		APILimiter:  apiLimiter,
		RPS:         cfg.APIUserRPS,
		Burst:       cfg.APIUserBurst,
		Logger:      logger,
	})
	if err != nil {
		return nil, nil, err
	}
	handler, err := httpx.Chain(
		withOperations(api, telemetry.MetricsHandler(), health.SQLite(db.Write), health.Valkey(vk)),
		httpx.Config{Logger: logger, Meter: meter, TrustedProxies: cfg.TrustedProxies})
	if err != nil {
		return nil, nil, err
	}

	server, err := authgrpc.NewServer(endpoint.MakeUserEndpoints(svc), authgrpc.ServerConfig{
		Token:         cfg.InternalGRPCToken,
		PreviousToken: cfg.InternalGRPCTokenPrevious,
		Reflection:    cfg.Env == "dev",
		Logger:        logger,
		Tracing:       true,
	})
	if err != nil {
		return nil, nil, err
	}
	return handler, server, nil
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
		addr = ":8081"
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
