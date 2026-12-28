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
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/connectors"
	"google.golang.org/grpc"
)

func TestInitPreservesCleanupAfterConnectorFailure(t *testing.T) {
	t.Parallel()

	failure := errors.New("connect failed")
	for _, test := range []struct {
		name      string
		failureAt int
	}{
		{name: "postgres", failureAt: 0},
		{name: "redis", failureAt: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
			if err != nil {
				t.Fatalf("NewApplicationLogger() error = %v", err)
			}
			states := []*connectorCallState{{}, {}}
			states[test.failureAt].connectErr = failure
			app := AppRunner{
				Logger:   logger,
				Postgres: &postgresConnectorStub{state: states[0]},
				Redis:    &redisConnectorStub{state: states[1]},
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
	var order []int
	var contexts []context.Context
	app := AppRunner{
		Logger: logger,
		Closeable: []func(context.Context) error{
			func(received context.Context) error {
				order = append(order, 1)
				contexts = append(contexts, received)
				return errors.New("close failed")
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
	go func() { result <- app.serve(ctx, listener) }()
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

func TestServeBoundsHTTPBodyReads(t *testing.T) {
	t.Parallel()
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	app := AppRunner{E: gin.New(), S: grpc.NewServer(), Logger: logger}
	bodyResult := make(chan error, 1)
	app.E.POST("/body", func(c *gin.Context) {
		_, err := c.GetRawData()
		bodyResult <- err
		c.Status(400)
	})
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- app.serve(ctx, listener) }()
	t.Cleanup(func() {
		cancel()
		app.S.Stop()
		_ = listener.Close()
		select {
		case err := <-result:
			if err != nil {
				t.Errorf("serve cleanup failed: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("serve did not stop after the body read")
		}
	})
	connection, err := net.DialTimeout("tcp", listener.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	if err := connection.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Write([]byte("POST /body HTTP/1.1\r\nHost: localhost\r\nContent-Length: 8\r\nConnection: close\r\n\r\nx")); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-bodyResult:
		var timeout net.Error
		if !errors.As(err, &timeout) || !timeout.Timeout() {
			t.Fatalf("incomplete request body error = %v, want timeout", err)
		}
	case <-time.After(12 * time.Second):
		t.Fatal("HTTP body read was not bounded by the server")
	}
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
