// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package integration_api

import (
	"bytes"
	"context"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/commons"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
)

func TestIntegrationOperationsUsePrincipalAndProjectTenant(t *testing.T) {
	tracked := map[string]struct{}{
		"GetAuditLog": {}, "GetAllAuditLog": {}, "CreateMetadata": {}, "Chat": {},
		"StreamChatBidirectionalUnified": {}, "Embedding": {}, "Reranking": {},
	}
	found := make(map[string]struct{}, len(tracked))
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, filename := range files {
		if strings.HasSuffix(filename, "_test.go") || filename == "unified_provider.go" {
			continue
		}
		fileSet := token.NewFileSet()
		file, err := parser.ParseFile(fileSet, filename, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", filename, err)
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Recv == nil || function.Body == nil {
				continue
			}
			if _, ok := tracked[function.Name.Name]; !ok {
				continue
			}
			var source bytes.Buffer
			if err := format.Node(&source, fileSet, function); err != nil {
				t.Fatalf("format %s:%s: %v", filename, function.Name.Name, err)
			}
			for _, required := range []string{
				"middleware_authentication.Principal(",
				"authentication.IdentityUser",
				"authentication.IdentityProjectCredential",
				"authentication.IdentityService",
				"projectContext := iAuth.Tenant()",
				"if err := iAuth.Require(authentication.RequireProject); err != nil",
			} {
				if !strings.Contains(source.String(), required) {
					t.Errorf("%s:%s missing authentication contract %q", filename, function.Name.Name, required)
				}
			}
			found[function.Name.Name] = struct{}{}
		}
	}
	if len(found) != len(tracked) {
		t.Fatalf("found authentication contracts for %v, want %v", found, tracked)
	}
}

func TestIntegrationRPCAuthenticationFailures(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	api := &integrationApi{logger: logger}
	auditAPI := &auditLoggingGRPCApi{}
	delegated, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 1},
		authentication.ServiceActor{ID: 9, Issuer: "workflow-api"},
		authentication.Tenant{OrganizationID: 7},
		authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "test-key"}}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	delegatedContext, err := middleware_authentication.ContextWithPrincipal(context.Background(), delegated)
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range []struct {
		name string
		call func(context.Context) error
	}{
		{"GetAuditLog", func(ctx context.Context) error { _, err := auditAPI.GetAuditLog(ctx, nil); return err }},
		{"GetAllAuditLog", func(ctx context.Context) error { _, err := auditAPI.GetAllAuditLog(ctx, nil); return err }},
		{"CreateMetadata", func(ctx context.Context) error { _, err := auditAPI.CreateMetadata(ctx, nil); return err }},
		{"Chat", func(ctx context.Context) error { _, err := api.Chat(ctx, nil, "unsupported"); return err }},
		{"StreamChatBidirectionalUnified", func(ctx context.Context) error { return api.StreamChatBidirectionalUnified(ctx, nil, nil) }},
		{"Embedding", func(ctx context.Context) error { _, err := api.Embedding(ctx, nil, "unsupported", nil); return err }},
		{"Reranking", func(ctx context.Context) error { _, err := api.Reranking(ctx, nil, "unsupported", nil); return err }},
	} {
		for _, test := range []struct {
			name    string
			ctx     context.Context
			code    codes.Code
			message string
		}{
			{"missing principal", context.Background(), codes.Unauthenticated, "Invalid authentication credentials"},
			{"organization credential", contextWithIntegrationPrincipal(t, authentication.Identity{Type: authentication.IdentityOrganizationCredential, ID: 3}, authentication.Tenant{OrganizationID: 7}), codes.PermissionDenied, "Access denied"},
			{"projectless user", contextWithIntegrationPrincipal(t, authentication.Identity{Type: authentication.IdentityUser, ID: 1}, authentication.Tenant{OrganizationID: 7}), codes.PermissionDenied, "Access denied"},
			{"tenantless user", contextWithIntegrationPrincipal(t, authentication.Identity{Type: authentication.IdentityUser, ID: 1}, authentication.Tenant{}), codes.PermissionDenied, "Access denied"},
			{"projectless delegated user", delegatedContext, codes.PermissionDenied, "Access denied"},
		} {
			t.Run(operation.name+"/"+test.name, func(t *testing.T) {
				err := operation.call(test.ctx)
				if status.Code(err) != test.code || status.Convert(err).Message() != test.message {
					t.Fatalf("authentication error = %v, want %s: %s", err, test.code, test.message)
				}
			})
		}
	}
}

func contextWithIntegrationPrincipal(t *testing.T, subject authentication.Identity, tenant authentication.Tenant) context.Context {
	t.Helper()
	proof := authentication.Proof{
		Method: authentication.AuthenticationUserSession,
		Reference: authentication.ProofReference{
			Type:  authentication.ProofReferenceUserSession,
			Value: "test-session",
		},
	}
	if subject.Type == authentication.IdentityOrganizationCredential {
		proof = authentication.Proof{
			Method: authentication.AuthenticationOrganizationCredential,
			Reference: authentication.ProofReference{
				Type:  authentication.ProofReferenceCredential,
				Value: "3",
			},
		}
	}
	principal, err := authentication.NewDirectPrincipal(subject, tenant, proof, nil)
	if err != nil {
		t.Fatalf("construct test principal: %v", err)
	}
	ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), principal)
	if err != nil {
		t.Fatalf("attach test principal: %v", err)
	}
	return ctx
}
