// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/improbable-eng/grpc-web/go/grpcweb"

	"github.com/soheilhy/cmux"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"

	web_authenticators "github.com/rapidaai/api/web-api/authenticator"
	"github.com/rapidaai/api/web-api/config"
	web_router "github.com/rapidaai/api/web-api/router"
	"github.com/rapidaai/pkg/authentication/policy"
	"github.com/rapidaai/pkg/authentication/resolver"
	rapida_client "github.com/rapidaai/pkg/clients/rapida"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/connectors"
	"github.com/rapidaai/pkg/middlewares"
	"github.com/rapidaai/pkg/middlewares/authentication"
	"github.com/rapidaai/pkg/utils"
)

// AppRunner owns the Web service configuration, transports, dependencies, and cleanup callbacks.
type AppRunner struct {
	E         *gin.Engine
	S         *grpc.Server
	Cfg       *config.WebAppConfig
	Logger    commons.Logger
	Postgres  connectors.PostgresConnector
	Redis     connectors.RedisConnector
	Clients   *rapida_client.RapidaClient
	Closeable []func(context.Context) error
}

func main() {
	ctx := context.Background()

	appRunner := AppRunner{E: gin.New()}
	if err := appRunner.ResolveConfig(); err != nil {
		log.Printf("web configuration failed: %v", err)
		panic(err)
	}
	if err := appRunner.Logging(); err != nil {
		log.Printf("web logger initialization failed: %v", err)
		panic(err)
	}
	// Initialization can register cleanup before returning an error, so arm cleanup first.
	defer appRunner.Close(ctx)

	appRunner.AllConnectors()

	if err := appRunner.Migrate(); err != nil {
		appRunner.Logger.Errorf("web migration failed: %v", err)
		panic(err)
	}
	if err := appRunner.Init(ctx); err != nil {
		appRunner.Logger.Errorf("web initialization failed: %v", err)
		panic(err)
	}

	authorizationPolicy, err := policy.NewWebAuthorizationPolicy()
	if err != nil {
		appRunner.Logger.Errorf("web authorization policy initialization failed: %v", err)
		panic(err)
	}
	appRunner.S = grpc.NewServer(
		grpc.ChainStreamInterceptor(
			middlewares.NewRequestLoggerStreamServerMiddleware(appRunner.Cfg.Name, appRunner.Logger),
			middlewares.NewRecoveryStreamServerMiddleware(appRunner.Logger),
			authentication.NewProjectStreamMiddleware(web_authenticators.NewProjectResolver(appRunner.Logger, appRunner.Postgres), appRunner.Logger),
			authentication.NewOrganizationStreamMiddleware(web_authenticators.NewOrganizationResolver(appRunner.Cfg.OrganizationCredentialFingerprintKey(), appRunner.Logger, appRunner.Postgres), appRunner.Logger),
			authentication.NewServiceStreamMiddleware(resolver.NewServicePrincipalResolver(appRunner.Cfg.Name, appRunner.Cfg.ServiceAuthenticationKey()), appRunner.Logger),
			authentication.NewUserStreamMiddleware(web_authenticators.NewUserResolver(appRunner.Logger, appRunner.Postgres), appRunner.Logger),
			authentication.NewPolicyStreamMiddleware(authorizationPolicy, appRunner.Logger),
		),
		grpc.ChainUnaryInterceptor(
			middlewares.NewRequestLoggerUnaryServerMiddleware(appRunner.Cfg.Name, appRunner.Logger),
			middlewares.NewRecoveryUnaryServerMiddleware(appRunner.Logger),
			authentication.NewProjectUnaryMiddleware(web_authenticators.NewProjectResolver(appRunner.Logger, appRunner.Postgres), appRunner.Logger),
			authentication.NewOrganizationUnaryMiddleware(web_authenticators.NewOrganizationResolver(appRunner.Cfg.OrganizationCredentialFingerprintKey(), appRunner.Logger, appRunner.Postgres), appRunner.Logger),
			authentication.NewServiceUnaryMiddleware(resolver.NewServicePrincipalResolver(appRunner.Cfg.Name, appRunner.Cfg.ServiceAuthenticationKey()), appRunner.Logger),
			authentication.NewUserUnaryMiddleware(web_authenticators.NewUserResolver(appRunner.Logger, appRunner.Postgres), appRunner.Logger),
			authentication.NewPolicyUnaryMiddleware(authorizationPolicy, appRunner.Logger),
		),
		grpc.MaxRecvMsgSize(commons.MaxRecvMsgSize), // 10 MB
		grpc.MaxSendMsgSize(commons.MaxSendMsgSize), // 10 MB
	)
	appRunner.AllMiddlewares(
		authentication.NewProjectHTTPMiddleware(web_authenticators.NewProjectResolver(appRunner.Logger, appRunner.Postgres), appRunner.Logger),
		authentication.NewOrganizationHTTPMiddleware(web_authenticators.NewOrganizationResolver(appRunner.Cfg.OrganizationCredentialFingerprintKey(), appRunner.Logger, appRunner.Postgres), appRunner.Logger),
		authentication.NewServiceHTTPMiddleware(resolver.NewServicePrincipalResolver(appRunner.Cfg.Name, appRunner.Cfg.ServiceAuthenticationKey()), appRunner.Logger),
		authentication.NewUserHTTPMiddleware(web_authenticators.NewUserResolver(appRunner.Logger, appRunner.Postgres), appRunner.Logger),
		authentication.NewPolicyHTTPMiddleware(authorizationPolicy, appRunner.Logger),
	)

	appRunner.AllRouters(appRunner.Cfg.OrganizationCredentialFingerprintKey())
	appRunner.AllProxyRouter()

	listener, err := net.Listen("tcp", fmt.Sprintf("%s:%d", appRunner.Cfg.Host, appRunner.Cfg.Port))
	if err != nil {
		appRunner.Logger.Errorf("web listener initialization failed: %v", err)
		panic(err)
	}

	signalContext, stopSignals := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	if err := appRunner.serve(signalContext, listener); err != nil {
		appRunner.Logger.Errorf("web server stopped unexpectedly: %v", err)
		panic(err)
	}
}

func (app *AppRunner) serve(ctx context.Context, listener net.Listener) error {
	cmuxListener := cmux.New(listener)
	// Match order sets routing priority, so protocol-specific listeners precede HTTP.
	grpcListener := cmuxListener.Match(cmux.HTTP2())
	grpcWebListener := cmuxListener.Match(
		cmux.HTTP1HeaderField("content-type", "application/grpc-web+proto"),
		cmux.HTTP1HeaderField("x-grpc-web", "1"),
	)
	httpListener := cmuxListener.Match(cmux.Any())

	ginServer := &http.Server{Handler: app.E, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 10 * time.Second}
	grpcWebServer := &http.Server{
		Handler:           grpcweb.WrapServer(app.S, grpcweb.WithOriginFunc(func(string) bool { return true })),
		ReadHeaderTimeout: 10 * time.Second,
	}

	group, groupContext := errgroup.WithContext(ctx)
	group.Go(func() error {
		if err := app.S.Serve(grpcListener); err != nil {
			if groupContext.Err() != nil {
				return nil
			}
			return fmt.Errorf("serve gRPC: %w", err)
		}
		if groupContext.Err() == nil {
			return errors.New("gRPC server stopped unexpectedly")
		}
		return nil
	})
	group.Go(func() error {
		if err := ginServer.Serve(httpListener); err != nil {
			if groupContext.Err() != nil {
				return nil
			}
			return fmt.Errorf("serve HTTP: %w", err)
		}
		if groupContext.Err() == nil {
			return errors.New("HTTP server stopped unexpectedly")
		}
		return nil
	})
	group.Go(func() error {
		if err := grpcWebServer.Serve(grpcWebListener); err != nil {
			if groupContext.Err() != nil {
				return nil
			}
			return fmt.Errorf("serve gRPC-Web: %w", err)
		}
		if groupContext.Err() == nil {
			return errors.New("gRPC-Web server stopped unexpectedly")
		}
		return nil
	})
	group.Go(func() error {
		if err := cmuxListener.Serve(); err != nil {
			if groupContext.Err() != nil {
				return nil
			}
			return fmt.Errorf("serve connection multiplexer: %w", err)
		}
		if groupContext.Err() == nil {
			return errors.New("connection multiplexer stopped unexpectedly")
		}
		return nil
	})
	group.Go(func() error {
		<-groupContext.Done()
		// Shutdown must outlive signal cancellation while active requests and streams drain.
		shutdownContext := context.WithoutCancel(ctx)
		// Independent tasks ensure one cleanup failure does not cancel sibling cleanup.
		var shutdownGroup errgroup.Group
		shutdownGroup.Go(func() error {
			cmuxListener.Close()
			if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				return fmt.Errorf("close server listener: %w", err)
			}
			return nil
		})
		shutdownGroup.Go(func() error {
			if err := ginServer.Shutdown(shutdownContext); err != nil && !errors.Is(err, net.ErrClosed) {
				return fmt.Errorf("shut down HTTP server: %w", err)
			}
			return nil
		})
		shutdownGroup.Go(func() error {
			if err := grpcWebServer.Shutdown(shutdownContext); err != nil && !errors.Is(err, net.ErrClosed) {
				return fmt.Errorf("shut down gRPC-Web server: %w", err)
			}
			return nil
		})
		shutdownGroup.Go(func() error {
			app.S.GracefulStop()
			return nil
		})
		return shutdownGroup.Wait()
	})

	return group.Wait()
}

// Logging initializes the application logger from the resolved service configuration.
func (app *AppRunner) Logging() error {
	aLogger, err := commons.NewApplicationLogger(
		commons.Level(app.Cfg.LogLevel),
		commons.Name(app.Cfg.Name),
	)
	if err != nil {
		return err
	}
	app.Logger = aLogger
	return nil
}

// AllConnectors constructs the configured data connectors without opening their connections.
func (g *AppRunner) AllConnectors() {
	g.Postgres = connectors.NewPostgresConnector(&g.Cfg.PostgresConfig, g.Logger)
	g.Redis = connectors.NewRedisConnector(&g.Cfg.RedisConfig, g.Logger)
}

// ResolveConfig loads the Web service configuration and selects the Gin runtime mode.
func (app *AppRunner) ResolveConfig() error {
	vConfig, err := config.InitConfig()
	if err != nil {
		return fmt.Errorf("initialize web configuration: %w", err)
	}

	cfg, err := config.GetApplicationConfig(vConfig)
	if err != nil {
		return fmt.Errorf("decode web configuration: %w", err)
	}

	app.Cfg = cfg
	gin.SetMode(gin.ReleaseMode)
	// debug mode of gin when running log in debug mode.
	if cfg.LogLevel == "debug" {
		gin.SetMode(gin.DebugMode)
	}
	return nil
}

// Init connects configured dependencies and registers cleanup callbacks for successful steps.
func (app *AppRunner) Init(ctx context.Context) error {
	if app.Postgres != nil {
		err := app.Postgres.Connect(ctx)
		if err != nil {
			return fmt.Errorf("connect postgres: %w", err)
		}
		app.Closeable = append(app.Closeable, app.Postgres.Disconnect)
	}
	if app.Redis != nil {
		err := app.Redis.Connect(ctx)
		if err != nil {
			return fmt.Errorf("connect redis: %w", err)
		}
		app.Closeable = append(app.Closeable, app.Redis.Disconnect)
	}

	clients, err := rapida_client.New(&app.Cfg.AppConfig, app.Logger, app.Redis)
	if err != nil {
		return fmt.Errorf("initialize internal clients: %w", err)
	}
	app.Clients = clients
	if app.Clients != nil {
		app.Closeable = append(app.Closeable, app.Clients.Close)
	}
	return nil
}

// Close unwinds cleanup callbacks in reverse registration order and logs individual failures.
func (app *AppRunner) Close(ctx context.Context) {
	if len(app.Closeable) > 0 {
		app.Logger.Debug("there are closeable references to closed")
		for index := len(app.Closeable) - 1; index >= 0; index-- {
			closeable := app.Closeable[index]
			err := closeable(ctx)
			if err != nil {
				app.Logger.Errorf("error while closing %v", err)
			}
		}
	}
}

// AllRouters registers the Web service HTTP and gRPC routes.
func (g *AppRunner) AllRouters(organizationCredentialKey []byte) {
	web_router.HealthCheckRoutes(g.Cfg, g.E, g.Logger, g.Postgres)
	web_router.WebApiRoute(g.Cfg, organizationCredentialKey, g.E, g.S, g.Logger, g.Postgres, g.Redis)
}

// AllProxyRouter registers the Web service proxy gRPC routes.
func (g *AppRunner) AllProxyRouter() {
	web_router.ProxyApiRoute(g.Cfg, g.S, g.Logger, g.Postgres, g.Redis, g.Clients)
}

// AllMiddlewares registers shared and authentication HTTP middleware in order.
func (g *AppRunner) AllMiddlewares(handlers ...gin.HandlerFunc) {
	g.RecoveryMiddleware()
	g.CorsMiddleware()
	g.RequestLoggerMiddleware()
	g.E.Use(handlers...)
}

// RecoveryMiddleware registers Gin panic recovery.
func (g *AppRunner) RecoveryMiddleware() {
	g.Logger.Info("Added Default Recovery middleware to the application.")
	g.E.Use(gin.Recovery())
}

// CorsMiddleware registers the Web service cross-origin request policy.
func (g *AppRunner) CorsMiddleware() {
	g.Logger.Info("Added Default Cors middleware to the application.")
	g.E.Use(cors.New(cors.Config{
		AllowAllOrigins: true,
		AllowMethods:    []string{"GET", "PUT", "POST", "DELETE", "PATCH", "OPTIONS"},
		AllowHeaders: []string{
			"Content-Type", "Content-Length", "Accept-Encoding", "Authorization", "Cache-Control",
			"Access-Control-Allow-Origin", "X-Grpc-Web", "X-Auth-Id", "X-Organization-Id", "X-Project-Id", "X-Api-Key",
			"X-Org-Key", "X-Internal-Service-Key",
		},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))
}

// RequestLoggerMiddleware registers HTTP request logging.
func (g *AppRunner) RequestLoggerMiddleware() {
	g.Logger.Info("Adding request middleware to the application.")
	g.E.Use(middlewares.NewRequestLoggerMiddleware(g.Cfg.Name, g.Logger))
}

// Migrate applies pending Web database migrations unless migration is disabled.
func (app *AppRunner) Migrate() error {
	skipMigration := flag.Bool("skip-migration", false, "Skip migration when provided, eg: -skip-migration")
	flag.Parse()
	if *skipMigration {
		app.Logger.Infof("Skipping migration due to -skip-migration flag")
		return nil
	}

	dsn := fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=%s",
		app.Cfg.PostgresConfig.Auth.User,
		app.Cfg.PostgresConfig.Auth.Password,
		app.Cfg.PostgresConfig.Host,
		app.Cfg.PostgresConfig.Port,
		app.Cfg.PostgresConfig.DBName,
		app.Cfg.PostgresConfig.SslMode,
	)
	currentDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current working directory: %w", err)
	}
	migrationsPath := fmt.Sprintf("file://%s/api/web-api/migrations", currentDir)
	m, err := migrate.New(migrationsPath, dsn)
	if err != nil {
		return fmt.Errorf("migration initialization failed: %w", err)
	}
	defer func() {
		sourceErr, databaseErr := m.Close()
		if sourceErr != nil {
			app.Logger.Errorf("Source closing error: %v", sourceErr)
		}
		if databaseErr != nil {
			app.Logger.Errorf("Database connection closing error: %v", databaseErr)
		}
	}()

	version, dirty, err := m.Version()
	if err != nil && err != migrate.ErrNilVersion {
		return fmt.Errorf("error fetching migration version: %w", err)
	}
	if dirty {
		app.Logger.Warnf("Database is in a dirty state at version: %d. Forcing clean...", version)
		if version == 0 {
			return fmt.Errorf("cannot force migration below version zero")
		}
		previousVersion, conversionErr := utils.Uint64ToInt(uint64(version - 1))
		if conversionErr != nil {
			return fmt.Errorf("invalid migration version: %w", conversionErr)
		}
		if err := m.Force(previousVersion); err != nil {
			return fmt.Errorf("failed to force migration version: %w", err)
		}
		app.Logger.Infof("Migration state forced to clean at version: %d. Proceeding with migration.", version-1)
	}

	if err := m.Up(); err != nil {
		if err == migrate.ErrNoChange {
			app.Logger.Infof("No migration changes detected.")
			return nil
		}
		return fmt.Errorf("migration failed: %w", err)
	}

	app.Logger.Infof("Migrations completed successfully.")
	return nil
}
