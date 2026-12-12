// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package assistant_socket

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	rapida_client "github.com/rapidaai/pkg/clients/rapida"
)

func TestAudioSocketEngineRetainsRapidaClient(t *testing.T) {
	client := &rapida_client.RapidaClient{}
	engine := &audioSocketEngine{rapidaClient: client}

	if engine.rapidaClient != client {
		t.Fatal("audioSocketEngine did not retain RapidaClient")
	}
}

func TestAudioSocketUsesCommandOwnedVaultClient(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "socket.go", nil, 0)
	if err != nil {
		t.Fatalf("parse socket.go: %v", err)
	}

	usesCommandVault := false
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if selector.Sel.Name == "NewVaultClientGRPC" {
			t.Fatal("AudioSocket constructs a route-local Vault client")
		}
		if selector.Sel.Name != "WithVaultClient" || len(call.Args) != 1 {
			return true
		}
		vault, ok := call.Args[0].(*ast.SelectorExpr)
		if !ok || vault.Sel.Name != "Vault" {
			return true
		}
		owner, ok := vault.X.(*ast.SelectorExpr)
		usesCommandVault = ok && owner.Sel.Name == "rapidaClient"
		return true
	})
	if !usesCommandVault {
		t.Fatal("AudioSocket does not use RapidaClient.Vault")
	}
}

func TestAudioSocketConnectRequiresCommandOwnedVaultClient(t *testing.T) {
	tests := []struct {
		name   string
		client *rapida_client.RapidaClient
	}{
		{name: "missing RapidaClient"},
		{name: "missing Vault client", client: &rapida_client.RapidaClient{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			engine := &audioSocketEngine{rapidaClient: test.client}
			if err := engine.Connect(context.Background()); err == nil {
				t.Fatal("Connect() error = nil")
			}
			if engine.listener != nil {
				t.Fatal("Connect() opened a listener without the shared Vault client")
			}
		})
	}
}

func TestAudioSocketBillingUsesProductUsage(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "socket.go", nil, 0)
	if err != nil {
		t.Fatalf("parse socket.go: %v", err)
	}

	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if ok && selector.Sel.Name == "ProductUsage" {
			found = true
		}
		return true
	})
	if !found {
		t.Fatal("audio socket billing does not use RapidaClient.ProductUsage")
	}
}

func TestAudioSocketTalkerReceivesRapidaClient(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "socket.go", nil, 0)
	if err != nil {
		t.Fatalf("parse socket.go: %v", err)
	}

	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if ok && selector.Sel.Name == "WithRapidaClient" {
			found = true
		}
		return true
	})
	if !found {
		t.Fatal("audio socket talker does not receive RapidaClient")
	}
}

func TestReadContextID_HappyPath(t *testing.T) {
	engine := &audioSocketEngine{}

	// Build a valid UUID frame: type=0x01, length=16, payload=16 bytes
	uuid := "550e8400-e29b-41d4-a716-446655440000"
	uuidHex := strings.ReplaceAll(uuid, "-", "")
	payload, err := hex.DecodeString(uuidHex)
	if err != nil {
		t.Fatalf("failed to decode UUID hex: %v", err)
	}

	var buf bytes.Buffer
	buf.WriteByte(0x01) // frame type UUID
	lenBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(lenBytes, uint16(len(payload)))
	buf.Write(lenBytes)
	buf.Write(payload)

	reader := bufio.NewReader(&buf)
	got, err := engine.readContextID(reader)
	if err != nil {
		t.Fatalf("readContextID returned error: %v", err)
	}
	if got != uuid {
		t.Errorf("readContextID = %q, want %q", got, uuid)
	}
}

func TestReadContextID_WrongFrameType(t *testing.T) {
	engine := &audioSocketEngine{}

	var buf bytes.Buffer
	buf.WriteByte(0x10) // wrong frame type
	lenBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(lenBytes, 16)
	buf.Write(lenBytes)
	buf.Write(make([]byte, 16))

	reader := bufio.NewReader(&buf)
	_, err := engine.readContextID(reader)
	if err == nil {
		t.Fatal("expected error for wrong frame type, got nil")
	}
	if !strings.Contains(err.Error(), "expected UUID frame") {
		t.Errorf("error should mention expected UUID frame, got: %v", err)
	}
}

func TestReadContextID_InvalidPayloadLength(t *testing.T) {
	engine := &audioSocketEngine{}

	var buf bytes.Buffer
	buf.WriteByte(0x01)
	lenBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(lenBytes, 10) // wrong payload length (not 16)
	buf.Write(lenBytes)
	buf.Write(make([]byte, 10))

	reader := bufio.NewReader(&buf)
	_, err := engine.readContextID(reader)
	if err == nil {
		t.Fatal("expected error for invalid payload length, got nil")
	}
	if !strings.Contains(err.Error(), "invalid UUID payload length") {
		t.Errorf("error should mention invalid UUID payload length, got: %v", err)
	}
}

func TestReadContextID_EmptyReader(t *testing.T) {
	engine := &audioSocketEngine{}

	var buf bytes.Buffer
	reader := bufio.NewReader(&buf)
	_, err := engine.readContextID(reader)
	if err == nil {
		t.Fatal("expected error for empty reader, got nil")
	}
}

func TestReadContextID_TruncatedLength(t *testing.T) {
	engine := &audioSocketEngine{}

	var buf bytes.Buffer
	buf.WriteByte(0x01) // frame type
	buf.WriteByte(0x00) // only 1 byte of length (need 2)

	reader := bufio.NewReader(&buf)
	_, err := engine.readContextID(reader)
	if err == nil {
		t.Fatal("expected error for truncated length, got nil")
	}
}

func TestReadContextID_TruncatedPayload(t *testing.T) {
	engine := &audioSocketEngine{}

	var buf bytes.Buffer
	buf.WriteByte(0x01)
	lenBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(lenBytes, 16)
	buf.Write(lenBytes)
	buf.Write(make([]byte, 8)) // only 8 bytes, need 16

	reader := bufio.NewReader(&buf)
	_, err := engine.readContextID(reader)
	if err == nil {
		t.Fatal("expected error for truncated payload, got nil")
	}
}
