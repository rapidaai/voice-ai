// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package main

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	assistant_config "github.com/rapidaai/api/assistant-api/config"
	"github.com/rapidaai/config"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/connectors"
	"google.golang.org/grpc"
)

func TestInitInitializesRapidaClient(t *testing.T) {
	t.Parallel()

	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatalf("NewApplicationLogger() error = %v", err)
	}
	app := AppRunner{
		Cfg: &assistant_config.AssistantConfig{AppConfig: config.AppConfig{
			Web:         config.ServiceHostConfig{Host: "passthrough:///web-api"},
			Integration: config.ServiceHostConfig{Host: "passthrough:///integration-api"},
			Endpoint:    config.ServiceHostConfig{Host: "passthrough:///endpoint-api"},
			Document:    config.ServiceHostConfig{Host: "http://document-api"},
		}},
		Logger: logger,
	}

	if err := app.Init(context.Background()); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	if app.Clients == nil {
		t.Fatal("Init() did not initialize RapidaClient")
	}
	if app.Clients.ProductUsage == nil {
		t.Fatal("Init() did not initialize ProductUsage")
	}
	if len(app.Closeable) != 1 {
		t.Fatalf("Closeable count = %d, want 1", len(app.Closeable))
	}
	app.Close(context.Background())
}

func TestInitPreservesCleanupAfterConnectorFailure(t *testing.T) {
	t.Parallel()

	failure := errors.New("connect failed")
	tests := []struct {
		name      string
		failureAt int
	}{
		{name: "postgres", failureAt: 0},
		{name: "redis", failureAt: 1},
		{name: "opensearch", failureAt: 2},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
			if err != nil {
				t.Fatalf("NewApplicationLogger() error = %v", err)
			}
			states := []*connectorCallState{{}, {}, {}}
			states[test.failureAt].connectErr = failure
			app := AppRunner{
				Logger:     logger,
				Postgres:   &postgresConnectorStub{state: states[0]},
				Redis:      &redisConnectorStub{state: states[1]},
				Opensearch: &openSearchConnectorStub{state: states[2]},
			}

			if err := app.Init(context.Background()); !errors.Is(err, failure) {
				t.Fatalf("Init() error = %v, want %v", err, failure)
			}
			if app.Clients != nil {
				t.Fatal("Init() exposed clients after connector failure")
			}
			if len(app.Closeable) != test.failureAt {
				t.Fatalf("Closeable count = %d, want %d", len(app.Closeable), test.failureAt)
			}
			for index, state := range states {
				wantConnectCalls := 0
				if index <= test.failureAt {
					wantConnectCalls = 1
				}
				if state.connectCalls != wantConnectCalls {
					t.Fatalf("connector %d Connect calls = %d, want %d", index, state.connectCalls, wantConnectCalls)
				}
			}

			app.Close(context.Background())
			for index, state := range states {
				wantDisconnectCalls := 0
				if index < test.failureAt {
					wantDisconnectCalls = 1
				}
				if state.disconnectCalls != wantDisconnectCalls {
					t.Fatalf("connector %d Disconnect calls = %d, want %d", index, state.disconnectCalls, wantDisconnectCalls)
				}
			}
		})
	}
}

func TestCloseRunsEveryCallbackWithCallerContext(t *testing.T) {
	t.Parallel()

	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatalf("NewApplicationLogger() error = %v", err)
	}
	type contextKey struct{}
	ctx := context.WithValue(context.Background(), contextKey{}, "close")
	closeFailure := errors.New("close failed")
	var order []int
	var contexts []context.Context
	app := AppRunner{
		Logger: logger,
		Closeable: []func(context.Context) error{
			func(received context.Context) error {
				order = append(order, 1)
				contexts = append(contexts, received)
				return closeFailure
			},
			func(received context.Context) error {
				order = append(order, 2)
				contexts = append(contexts, received)
				return nil
			},
		},
	}

	app.Close(ctx)
	if len(order) != 2 || order[0] != 2 || order[1] != 1 {
		t.Fatalf("close order = %v, want [2 1]", order)
	}
	for index, received := range contexts {
		if received != ctx {
			t.Fatalf("callback %d received a different context", index)
		}
	}
}

func TestAllEngineSkipsUnconfiguredTransports(t *testing.T) {
	t.Parallel()

	app := AppRunner{Cfg: &assistant_config.AssistantConfig{}}

	if err := app.AllEngine(context.Background()); err != nil {
		t.Fatalf("AllEngine() error = %v", err)
	}
	if len(app.Closeable) != 0 {
		t.Fatalf("Closeable count = %d, want 0", len(app.Closeable))
	}
}

func TestServeStopsOnContextCancellation(t *testing.T) {
	t.Parallel()

	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatalf("NewApplicationLogger() error = %v", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	app := AppRunner{E: gin.New(), S: grpc.NewServer(), Logger: logger}
	t.Cleanup(func() {
		app.S.Stop()
		_ = listener.Close()
	})

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		result <- app.serve(ctx, listener)
	}()
	cancel()

	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("serve() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("serve() did not stop after cancellation")
	}
}

func TestServeReturnsUnexpectedListenerFailure(t *testing.T) {
	t.Parallel()

	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatalf("NewApplicationLogger() error = %v", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	if err := listener.Close(); err != nil {
		t.Fatalf("listener Close() error = %v", err)
	}
	app := AppRunner{E: gin.New(), S: grpc.NewServer(), Logger: logger}
	t.Cleanup(app.S.Stop)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := app.serve(ctx, listener); err == nil {
		t.Fatal("serve() error = nil, want listener failure")
	}
}

func BenchmarkAppRunnerCloseParallel(b *testing.B) {
	logger, err := commons.NewApplicationLogger(
		commons.Level("error"),
		commons.EnableConsole(true),
		commons.EnableFile(false),
	)
	if err != nil {
		b.Fatalf("NewApplicationLogger() error = %v", err)
	}
	ctx := context.Background()
	scenarios := []struct {
		name      string
		callbacks int
	}{
		{name: "empty", callbacks: 0},
		{name: "single_callback", callbacks: 1},
		{name: "eight_callbacks", callbacks: 8},
	}
	for _, scenario := range scenarios {
		b.Run(scenario.name, func(b *testing.B) {
			closeable := make([]func(context.Context) error, scenario.callbacks)
			for index := range closeable {
				closeable[index] = func(context.Context) error { return nil }
			}
			app := AppRunner{Logger: logger, Closeable: closeable}
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(parallel *testing.PB) {
				for parallel.Next() {
					app.Close(ctx)
				}
			})
		})
	}
}

func BenchmarkAllEngineWithoutOptionalTransportsParallel(b *testing.B) {
	app := AppRunner{Cfg: &assistant_config.AssistantConfig{}}
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(parallel *testing.PB) {
		for parallel.Next() {
			if err := app.AllEngine(ctx); err != nil {
				b.Errorf("AllEngine() error = %v", err)
			}
		}
	})
}

type connectorCallState struct {
	connectCalls    int
	disconnectCalls int
	connectErr      error
}

func (state *connectorCallState) connect(context.Context) error {
	state.connectCalls++
	return state.connectErr
}

func (state *connectorCallState) disconnect(context.Context) error {
	state.disconnectCalls++
	return nil
}

type postgresConnectorStub struct {
	connectors.PostgresConnector
	state *connectorCallState
}

func (stub *postgresConnectorStub) Connect(ctx context.Context) error {
	return stub.state.connect(ctx)
}

func (*postgresConnectorStub) Name() string { return "postgres-test" }

func (stub *postgresConnectorStub) IsConnected(context.Context) bool {
	return stub.state.connectCalls > 0 && stub.state.connectErr == nil
}

func (stub *postgresConnectorStub) Disconnect(ctx context.Context) error {
	return stub.state.disconnect(ctx)
}

type redisConnectorStub struct {
	connectors.RedisConnector
	state *connectorCallState
}

func (stub *redisConnectorStub) Connect(ctx context.Context) error {
	return stub.state.connect(ctx)
}

func (*redisConnectorStub) Name() string { return "redis-test" }

func (stub *redisConnectorStub) IsConnected(context.Context) bool {
	return stub.state.connectCalls > 0 && stub.state.connectErr == nil
}

func (stub *redisConnectorStub) Disconnect(ctx context.Context) error {
	return stub.state.disconnect(ctx)
}

type openSearchConnectorStub struct {
	connectors.OpenSearchConnector
	state *connectorCallState
}

func (stub *openSearchConnectorStub) Connect(ctx context.Context) error {
	return stub.state.connect(ctx)
}

func (*openSearchConnectorStub) Name() string { return "opensearch-test" }

func (stub *openSearchConnectorStub) IsConnected(context.Context) bool {
	return stub.state.connectCalls > 0 && stub.state.connectErr == nil
}

func (stub *openSearchConnectorStub) Disconnect(ctx context.Context) error {
	return stub.state.disconnect(ctx)
}
