// Command auth runs the auth service: the public REST API and the internal gRPC
// API. "auth healthcheck" checks a running service.
package main

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/limits"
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
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ops"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/otel"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/valkeyx"
)

const (
	serviceName = "auth"
	// defaultHTTPAddr is for the health check, which doesn't load the
	// configuration.
	defaultHTTPAddr = ":8081"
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
		return ops.Healthcheck(ctx, getenv, defaultHTTPAddr)
	}
	return fmt.Errorf("unknown arguments %q; use no argument or healthcheck", args)
}

func serve(ctx context.Context, getenv config.LookupFunc, stdout io.Writer) (err error) {
	cfg, err := config.LoadAuth(getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	ipLimits, err := limits.Load(getenv)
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
	handler, grpcServer, err := build(cfg, ipLimits, logger, telemetry, db, vk) //nolint:contextcheck
	if err != nil {
		return err
	}

	var listenConfig net.ListenConfig
	grpcListener, err := listenConfig.Listen(ctx, "tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("listen for gRPC: %w", err)
	}
	httpServer := httpx.NewServer(cfg.HTTPAddr, handler)
	httpServer.ErrorLog = ops.ServerErrorLog(logger)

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
func build(cfg config.Auth, ipLimits limits.IP, logger *slog.Logger, telemetry *otel.Telemetry, db *sqlitex.DB, vk *valkeyx.Client,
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

	registerLimiter, err := limiter("register")
	if err != nil {
		return nil, nil, err
	}
	refreshLimiter, err := limiter("refresh")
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

		RegisterLimiter:  registerLimiter,
		RefreshLimiter:   refreshLimiter,
		RegisterIPPerMin: ipLimits.RegisterPerMin,
		RefreshIPPerMin:  ipLimits.RefreshPerMin,
	})
	if err != nil {
		return nil, nil, err
	}
	handler, err := httpx.Chain(
		ops.Handler(api, telemetry.MetricsHandler(), health.SQLite(db.Write), health.Valkey(vk)),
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
