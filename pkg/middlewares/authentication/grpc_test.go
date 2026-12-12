// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package authentication

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	grpc_metadata "google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"

	principal_authentication "github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/authentication/authorizer"
	authentication_jwt "github.com/rapidaai/pkg/authentication/jwt"
	"github.com/rapidaai/pkg/authentication/resolver"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/types"
)

var authenticationMiddlewareTestLogger = func() commons.Logger {
	logger, err := commons.NewApplicationLogger(
		commons.Name("authentication-middleware-test"),
		commons.EnableConsole(true),
		commons.EnableFile(false),
	)
	if err != nil {
		panic(err)
	}
	return logger
}()

type grpcChainServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (stream *grpcChainServerStream) Context() context.Context { return stream.ctx }

type grpcProjectSource struct {
	calls int
	err   error
	token string
}

func (source *grpcProjectSource) ResolveProjectCredential(_ context.Context, token string) (principal_authentication.Authentication, error) {
	source.calls++
	source.token = token
	if source.err != nil {
		return principal_authentication.Authentication{}, source.err
	}
	return principal_authentication.NewDirectAuthentication(
		principal_authentication.Identity{Type: principal_authentication.IdentityProjectCredential, ID: 31},
		principal_authentication.Tenant{OrganizationID: 7, ProjectID: 9},
		principal_authentication.Proof{Method: principal_authentication.AuthenticationProjectCredential, Audience: principal_authentication.AudienceManagement, Reference: principal_authentication.ProofReference{Type: principal_authentication.ProofReferenceCredential, Value: "31"}},
		nil,
		[]principal_authentication.Organization{{ID: 7, Name: "Organization", Projects: []principal_authentication.Project{{ID: 9, Name: "Project", Roles: []principal_authentication.Role{{ID: 21, Key: "project_reader", Name: "Project Reader", Scope: principal_authentication.RoleScopeProject, Subject: principal_authentication.RoleSubjectProjectToken, DefinitionType: principal_authentication.RoleDefinitionBuiltIn, Permissions: []principal_authentication.Permission{{ID: 22, Key: "project.assistant.read", Scope: principal_authentication.RoleScopeProject, Name: "Read assistants"}}}}}}}},
	)
}

type grpcOrganizationSource struct {
	calls int
	err   error
	token string
}

func (source *grpcOrganizationSource) ResolveOrganizationCredential(_ context.Context, token string) (principal_authentication.Authentication, error) {
	source.calls++
	source.token = token
	if source.err != nil {
		return principal_authentication.Authentication{}, source.err
	}
	return principal_authentication.NewDirectAuthentication(
		principal_authentication.Identity{Type: principal_authentication.IdentityOrganizationCredential, ID: 41},
		principal_authentication.Tenant{OrganizationID: 7},
		principal_authentication.Proof{Method: principal_authentication.AuthenticationOrganizationCredential, Reference: principal_authentication.ProofReference{Type: principal_authentication.ProofReferenceCredential, Value: "41"}},
		nil, []principal_authentication.Organization{{ID: 7, Name: "Organization"}},
	)
}

type grpcUserSource struct {
	calls          int
	organizationID uint64
	token          string
	err            error
}

func (source *grpcUserSource) ResolveUserCredential(_ context.Context, token string, userID uint64, organizationID uint64, projectID uint64) (principal_authentication.Authentication, error) {
	source.calls++
	source.organizationID = organizationID
	source.token = token
	if source.err != nil {
		return principal_authentication.Authentication{}, source.err
	}
	if organizationID == 0 {
		organizationID = 7
	}
	organization := principal_authentication.Organization{ID: organizationID, Name: "Organization", Roles: []principal_authentication.Role{{ID: 31, Key: "organization_reader", Name: "Organization Reader", Scope: principal_authentication.RoleScopeOrganization, Subject: principal_authentication.RoleSubjectUser, DefinitionType: principal_authentication.RoleDefinitionBuiltIn, Permissions: []principal_authentication.Permission{{ID: 32, Key: "organization.user.read", Scope: principal_authentication.RoleScopeOrganization, Name: "Read users"}}}}}
	if projectID != 0 {
		organization.Projects = []principal_authentication.Project{{ID: projectID, Name: "Project", Roles: []principal_authentication.Role{{ID: 33, Key: "project_reader", Name: "Project Reader", Scope: principal_authentication.RoleScopeProject, Subject: principal_authentication.RoleSubjectUser, DefinitionType: principal_authentication.RoleDefinitionBuiltIn, Permissions: []principal_authentication.Permission{{ID: 34, Key: "project.assistant.read", Scope: principal_authentication.RoleScopeProject, Name: "Read assistants"}}}}}}
	}
	return principal_authentication.NewDirectAuthentication(
		principal_authentication.Identity{Type: principal_authentication.IdentityUser, ID: userID},
		principal_authentication.Tenant{OrganizationID: organizationID, ProjectID: projectID},
		principal_authentication.Proof{Method: principal_authentication.AuthenticationUserSession, Reference: principal_authentication.ProofReference{Type: principal_authentication.ProofReferenceUserSession, Value: "12"}},
		&principal_authentication.User{ID: userID, Name: "User", Email: "user@example.com", Status: "ACTIVE"},
		[]principal_authentication.Organization{organization},
	)
}

type grpcServicePolicy struct {
	policies map[string]authorizer.RoutePolicy
}

func (policy grpcServicePolicy) GRPCPolicy(route string) (authorizer.RoutePolicy, bool) {
	value, exists := policy.policies[route]
	return value, exists
}

func (grpcServicePolicy) HTTPPolicy(string) (authorizer.RoutePolicy, bool) {
	return authorizer.RoutePolicy{}, false
}

func grpcUserPrincipal(t *testing.T) principal_authentication.Principal {
	t.Helper()
	value, err := principal_authentication.NewDirectPrincipal(
		principal_authentication.Identity{Type: principal_authentication.IdentityUser, ID: 11},
		principal_authentication.Tenant{OrganizationID: 7},
		principal_authentication.Proof{
			Method: principal_authentication.AuthenticationUserSession,
			Reference: principal_authentication.ProofReference{
				Type: principal_authentication.ProofReferenceUserSession, Value: "12",
			},
		},
		[]principal_authentication.PermissionKey{"organization.user.read"},
	)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func grpcProjectPrincipal(t *testing.T) principal_authentication.Principal {
	t.Helper()
	value, err := principal_authentication.NewDirectPrincipal(
		principal_authentication.Identity{Type: principal_authentication.IdentityProjectCredential, ID: 31},
		principal_authentication.Tenant{OrganizationID: 7, ProjectID: 9},
		principal_authentication.Proof{
			Method: principal_authentication.AuthenticationProjectCredential, Audience: principal_authentication.AudienceManagement,
			Reference: principal_authentication.ProofReference{Type: principal_authentication.ProofReferenceCredential, Value: "31"},
		},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func grpcDelegatedProjectPrincipal(t *testing.T) principal_authentication.Principal {
	t.Helper()
	value, err := principal_authentication.NewDelegatedPrincipal(
		principal_authentication.Identity{Type: principal_authentication.IdentityProjectCredential, ID: 31},
		principal_authentication.ServiceActor{ID: 1, Issuer: "internal"},
		principal_authentication.Tenant{OrganizationID: 7, ProjectID: 9},
		principal_authentication.Proof{
			Method: principal_authentication.AuthenticationServiceAssertion, Audience: principal_authentication.AudienceRapidaInternal,
			Reference: principal_authentication.ProofReference{Type: principal_authentication.ProofReferenceSigningKey, Value: "test-key"},
		},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

type grpcAuthenticationFixture struct {
	name              string
	unary             grpc.UnaryServerInterceptor
	stream            grpc.StreamServerInterceptor
	valid             grpc_metadata.MD
	malformed         grpc_metadata.MD
	repeated          grpc_metadata.MD
	blankFirst        grpc_metadata.MD
	rejected          grpc_metadata.MD
	malformedComplete bool
	calls             func() int
	selected          func() string
	wantSelected      string
	reject            func(bool)
}

func grpcAuthenticationFixtures(t *testing.T) []grpcAuthenticationFixture {
	t.Helper()

	projectSource := &grpcProjectSource{}
	projectResolver := resolver.NewProjectPrincipalResolver(projectSource)
	organizationSource := &grpcOrganizationSource{}
	organizationResolver := resolver.NewOrganizationPrincipalResolver(organizationSource)
	userSource := &grpcUserSource{}
	userResolver := resolver.NewUserPrincipalResolver(userSource)
	key := bytes.Repeat([]byte{1}, sha256.Size)
	issuer, err := authentication_jwt.NewIssuer("web-api", key)
	if err != nil {
		t.Fatal(err)
	}
	assertion, err := issuer.Issue(
		principal_authentication.Identity{Type: principal_authentication.IdentityService, ID: 71, Issuer: "workflow-api"},
		principal_authentication.Tenant{OrganizationID: 7}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	serviceResolver := resolver.NewServicePrincipalResolver("web-api", key)

	return []grpcAuthenticationFixture{
		{
			name: "project", unary: NewProjectUnaryMiddleware(projectResolver, authenticationMiddlewareTestLogger), stream: NewProjectStreamMiddleware(projectResolver, authenticationMiddlewareTestLogger),
			valid:             grpc_metadata.Pairs(types.PROJECT_SCOPE_KEY, types.PROJECT_KEY_PREFIX+"secret"),
			malformed:         grpc_metadata.Pairs(types.PROJECT_SCOPE_KEY, types.PROJECT_KEY_PREFIX),
			repeated:          grpc_metadata.MD{types.PROJECT_SCOPE_KEY: {types.PROJECT_KEY_PREFIX + "secret", types.PROJECT_KEY_PREFIX + "rejected"}},
			blankFirst:        grpc_metadata.MD{types.PROJECT_SCOPE_KEY: {" ", types.PROJECT_KEY_PREFIX + "secret"}},
			rejected:          grpc_metadata.Pairs(types.PROJECT_SCOPE_KEY, types.PROJECT_KEY_PREFIX+"rejected"),
			malformedComplete: true,
			calls:             func() int { return projectSource.calls },
			selected:          func() string { return projectSource.token },
			wantSelected:      "secret",
			reject: func(enabled bool) {
				projectSource.err = nil
				if enabled {
					projectSource.err = errors.New("project credential rejected")
				}
			},
		},
		{
			name: "organization", unary: NewOrganizationUnaryMiddleware(organizationResolver, authenticationMiddlewareTestLogger), stream: NewOrganizationStreamMiddleware(organizationResolver, authenticationMiddlewareTestLogger),
			valid:        grpc_metadata.Pairs(types.ORG_SCOPE_KEY, "organization-secret"),
			malformed:    grpc_metadata.Pairs(types.ORG_SCOPE_KEY, " "),
			repeated:     grpc_metadata.MD{types.ORG_SCOPE_KEY: {"organization-secret", "rejected"}},
			blankFirst:   grpc_metadata.MD{types.ORG_SCOPE_KEY: {" ", "organization-secret"}},
			rejected:     grpc_metadata.Pairs(types.ORG_SCOPE_KEY, "rejected"),
			calls:        func() int { return organizationSource.calls },
			selected:     func() string { return organizationSource.token },
			wantSelected: "organization-secret",
			reject: func(enabled bool) {
				organizationSource.err = nil
				if enabled {
					organizationSource.err = errors.New("organization credential rejected")
				}
			},
		},
		{
			name: "service", unary: NewServiceUnaryMiddleware(serviceResolver, authenticationMiddlewareTestLogger), stream: NewServiceStreamMiddleware(serviceResolver, authenticationMiddlewareTestLogger),
			valid:      grpc_metadata.Pairs(types.SERVICE_SCOPE_KEY, assertion),
			malformed:  grpc_metadata.Pairs(types.SERVICE_SCOPE_KEY, " "),
			repeated:   grpc_metadata.MD{types.SERVICE_SCOPE_KEY: {assertion, "legacy-token"}},
			blankFirst: grpc_metadata.MD{types.SERVICE_SCOPE_KEY: {" ", assertion}},
			rejected:   grpc_metadata.Pairs(types.SERVICE_SCOPE_KEY, "legacy-token"),
		},
		{
			name: "user", unary: NewUserUnaryMiddleware(userResolver, authenticationMiddlewareTestLogger), stream: NewUserStreamMiddleware(userResolver, authenticationMiddlewareTestLogger),
			valid: grpc_metadata.Pairs(
				types.AUTHORIZATION_KEY, "session", types.AUTH_KEY, "11", types.ORGANIZATION_KEY, "7",
			),
			malformed: grpc_metadata.Pairs(types.AUTHORIZATION_KEY, "session"),
			repeated: grpc_metadata.MD{
				types.AUTHORIZATION_KEY: {"session", "rejected"}, types.AUTH_KEY: {"11"},
			},
			blankFirst: grpc_metadata.MD{
				types.AUTHORIZATION_KEY: {" ", "session"}, types.AUTH_KEY: {"11"},
			},
			rejected: grpc_metadata.Pairs(
				types.AUTHORIZATION_KEY, "rejected", types.AUTH_KEY, "11",
			),
			calls:        func() int { return userSource.calls },
			selected:     func() string { return userSource.token },
			wantSelected: "session",
			reject: func(enabled bool) {
				userSource.err = nil
				if enabled {
					userSource.err = errors.New("user credential rejected")
				}
			},
		},
	}
}

func grpcUnaryChain(interceptors ...grpc.UnaryServerInterceptor) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		chained := handler
		for index := len(interceptors) - 1; index >= 0; index-- {
			interceptor := interceptors[index]
			next := chained
			chained = func(ctx context.Context, req any) (any, error) {
				return interceptor(ctx, req, info, next)
			}
		}
		return chained(ctx, req)
	}
}

func grpcStreamChain(interceptors ...grpc.StreamServerInterceptor) grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		chained := handler
		for index := len(interceptors) - 1; index >= 0; index-- {
			interceptor := interceptors[index]
			next := chained
			chained = func(srv any, stream grpc.ServerStream) error {
				return interceptor(srv, stream, info, next)
			}
		}
		return chained(srv, stream)
	}
}

func TestProjectGRPCAuthentication(t *testing.T) {
	source := &grpcProjectSource{}
	principalResolver := resolver.NewProjectPrincipalResolver(source)
	ctx := grpc_metadata.NewIncomingContext(context.Background(), grpc_metadata.Pairs(types.PROJECT_SCOPE_KEY, types.PROJECT_KEY_PREFIX+"secret"))
	called := false
	_, err := NewProjectUnaryMiddleware(principalResolver, authenticationMiddlewareTestLogger)(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test.Project/Unary"}, func(ctx context.Context, _ any) (any, error) {
		called = true
		value, exists := Principal(ctx)
		if !exists || value.Subject() != (principal_authentication.Identity{Type: principal_authentication.IdentityProjectCredential, ID: 31}) {
			t.Fatalf("principal = %+v, %v", value.Subject(), exists)
		}
		return nil, nil
	})
	if err != nil || !called || source.calls != 1 || source.token != "secret" {
		t.Fatalf("unary error = %v, called = %v, calls = %d, token = %q", err, called, source.calls, source.token)
	}

	called = false
	err = NewProjectStreamMiddleware(principalResolver, authenticationMiddlewareTestLogger)(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: "/test.Project/Stream"}, func(_ any, stream grpc.ServerStream) error {
		called = true
		if _, exists := Principal(stream.Context()); !exists {
			t.Fatal("stream principal missing")
		}
		return nil
	})
	if err != nil || !called || source.calls != 2 || source.token != "secret" {
		t.Fatalf("stream error = %v, called = %v, calls = %d, token = %q", err, called, source.calls, source.token)
	}
}

func TestGRPCAuthenticationAbsenceExistingPrincipalAndCancellation(t *testing.T) {
	source := &grpcProjectSource{}
	principalResolver := resolver.NewProjectPrincipalResolver(source)
	called := false
	_, err := NewProjectUnaryMiddleware(principalResolver, authenticationMiddlewareTestLogger)(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/test.Project/Absent"}, func(context.Context, any) (any, error) {
		called = true
		return nil, nil
	})
	if err != nil || !called || source.calls != 0 {
		t.Fatalf("absent error = %v, called = %v, calls = %d", err, called, source.calls)
	}

	conflict, err := ContextWithPrincipal(context.Background(), grpcUserPrincipal(t))
	if err != nil {
		t.Fatal(err)
	}
	conflict = grpc_metadata.NewIncomingContext(conflict, grpc_metadata.Pairs(types.PROJECT_SCOPE_KEY, "secret"))
	existingCalled := false
	if _, err := NewProjectUnaryMiddleware(principalResolver, authenticationMiddlewareTestLogger)(conflict, nil, &grpc.UnaryServerInfo{}, func(context.Context, any) (any, error) {
		existingCalled = true
		return nil, nil
	}); err != nil || !existingCalled || source.calls != 0 {
		t.Fatalf("existing principal error = %v, called = %v, calls = %d", err, existingCalled, source.calls)
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	canceled = grpc_metadata.NewIncomingContext(canceled, grpc_metadata.Pairs(types.PROJECT_SCOPE_KEY, "secret"))
	if _, err := NewProjectUnaryMiddleware(principalResolver, authenticationMiddlewareTestLogger)(canceled, nil, &grpc.UnaryServerInfo{}, func(context.Context, any) (any, error) {
		t.Fatal("canceled request reached handler")
		return nil, nil
	}); status.Code(err) != codes.Canceled || source.calls != 0 {
		t.Fatalf("canceled code = %v, calls = %d", status.Code(err), source.calls)
	}

	nilCalled := false
	if _, err := NewProjectUnaryMiddleware(nil, authenticationMiddlewareTestLogger)(context.Background(), nil, &grpc.UnaryServerInfo{}, func(context.Context, any) (any, error) {
		nilCalled = true
		return nil, nil
	}); err != nil || !nilCalled {
		t.Fatalf("nil resolver error = %v, called = %v", err, nilCalled)
	}
}

func TestGRPCAuthenticationUsesFirstMetadataValue(t *testing.T) {
	for _, fixture := range grpcAuthenticationFixtures(t) {
		fixture := fixture
		t.Run(fixture.name, func(t *testing.T) {
			// Case: unary authentication resolves the first nonblank metadata value.
			before := 0
			if fixture.calls != nil {
				before = fixture.calls()
			}
			ctx := grpc_metadata.NewIncomingContext(context.Background(), fixture.repeated)
			unaryCalled := false
			_, err := fixture.unary(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test.Authentication/Repeated"}, func(ctx context.Context, _ any) (any, error) {
				unaryCalled = true
				if _, exists := Principal(ctx); !exists {
					t.Fatal("unary principal missing")
				}
				return nil, nil
			})
			if err != nil || !unaryCalled {
				t.Fatalf("unary error = %v, called = %v", err, unaryCalled)
			}
			if fixture.calls != nil && fixture.calls() != before+1 {
				t.Fatalf("unary resolver calls = %d, want %d", fixture.calls(), before+1)
			}
			if fixture.selected != nil && fixture.selected() != fixture.wantSelected {
				t.Fatalf("unary selected value = %q, want %q", fixture.selected(), fixture.wantSelected)
			}

			// Case: streaming authentication resolves the first nonblank metadata value.
			if fixture.calls != nil {
				before = fixture.calls()
			}
			streamCalled := false
			err = fixture.stream(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: "/test.Authentication/Repeated"}, func(_ any, stream grpc.ServerStream) error {
				streamCalled = true
				if _, exists := Principal(stream.Context()); !exists {
					t.Fatal("stream principal missing")
				}
				return nil
			})
			if err != nil || !streamCalled {
				t.Fatalf("stream error = %v, called = %v", err, streamCalled)
			}
			if fixture.calls != nil && fixture.calls() != before+1 {
				t.Fatalf("stream resolver calls = %d, want %d", fixture.calls(), before+1)
			}
			if fixture.selected != nil && fixture.selected() != fixture.wantSelected {
				t.Fatalf("stream selected value = %q, want %q", fixture.selected(), fixture.wantSelected)
			}

			// Case: a blank first unary value is incomplete even when a later value is nonblank.
			if fixture.calls != nil {
				before = fixture.calls()
			}
			ctx = grpc_metadata.NewIncomingContext(context.Background(), fixture.blankFirst)
			_, err = fixture.unary(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test.Authentication/BlankFirst"}, func(ctx context.Context, _ any) (any, error) {
				if _, exists := Principal(ctx); exists {
					t.Fatal("blank first unary value created a principal")
				}
				return nil, nil
			})
			if err != nil || fixture.calls != nil && fixture.calls() != before {
				t.Fatalf("blank first unary error = %v", err)
			}

			// Case: a blank first stream value is incomplete even when a later value is nonblank.
			err = fixture.stream(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: "/test.Authentication/BlankFirst"}, func(_ any, stream grpc.ServerStream) error {
				if _, exists := Principal(stream.Context()); exists {
					t.Fatal("blank first stream value created a principal")
				}
				return nil
			})
			if err != nil || fixture.calls != nil && fixture.calls() != before {
				t.Fatalf("blank first stream error = %v", err)
			}
		})
	}
}

func TestOrganizationAndUserGRPCAuthentication(t *testing.T) {
	organizationResolver := resolver.NewOrganizationPrincipalResolver(&grpcOrganizationSource{})
	organizationContext := grpc_metadata.NewIncomingContext(context.Background(), grpc_metadata.Pairs(types.ORG_SCOPE_KEY, "organization-secret"))
	_, err := NewOrganizationUnaryMiddleware(organizationResolver, authenticationMiddlewareTestLogger)(organizationContext, nil, &grpc.UnaryServerInfo{}, func(ctx context.Context, _ any) (any, error) {
		value, exists := Principal(ctx)
		if !exists || value.Subject().Type != principal_authentication.IdentityOrganizationCredential {
			t.Fatalf("organization principal = %+v, %v", value.Subject(), exists)
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := NewOrganizationStreamMiddleware(organizationResolver, authenticationMiddlewareTestLogger)(nil, &grpcChainServerStream{ctx: organizationContext}, &grpc.StreamServerInfo{}, func(_ any, stream grpc.ServerStream) error {
		value, exists := Principal(stream.Context())
		if !exists || value.Subject().Type != principal_authentication.IdentityOrganizationCredential {
			t.Fatalf("organization stream principal = %+v, %v", value.Subject(), exists)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	userSource := &grpcUserSource{}
	userResolver := resolver.NewUserPrincipalResolver(userSource)
	userContext := grpc_metadata.NewIncomingContext(context.Background(), grpc_metadata.Pairs(
		types.AUTHORIZATION_KEY, "session", types.AUTH_KEY, "11", types.ORGANIZATION_KEY, "7",
	))
	_, err = NewUserUnaryMiddleware(userResolver, authenticationMiddlewareTestLogger)(userContext, nil, &grpc.UnaryServerInfo{}, func(ctx context.Context, _ any) (any, error) {
		value, exists := Principal(ctx)
		if !exists || value.Subject().Type != principal_authentication.IdentityUser {
			t.Fatalf("user principal = %+v, %v", value.Subject(), exists)
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := NewUserStreamMiddleware(userResolver, authenticationMiddlewareTestLogger)(nil, &grpcChainServerStream{ctx: userContext}, &grpc.StreamServerInfo{}, func(_ any, stream grpc.ServerStream) error {
		value, exists := Principal(stream.Context())
		if !exists || value.Subject().Type != principal_authentication.IdentityUser {
			t.Fatalf("user stream principal = %+v, %v", value.Subject(), exists)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if userSource.organizationID != 7 {
		t.Fatalf("selected organization = %d", userSource.organizationID)
	}
}

func TestUserGRPCValidatesSelectedOrganization(t *testing.T) {
	userSource := &grpcUserSource{}
	userResolver := resolver.NewUserPrincipalResolver(userSource)
	for _, test := range []struct {
		name           string
		values         []string
		wantAuthorized bool
		wantID         uint64
	}{
		// Case: a blank optional selector is ignored.
		{name: "blank", values: []string{" "}, wantAuthorized: true},
		// Case: the first supplied selector is used.
		{name: "multiple", values: []string{"7", "8"}, wantAuthorized: true, wantID: 7},
		// Case: a malformed selected value is rejected.
		{name: "malformed", values: []string{"not-an-id"}},
		// Case: an out-of-range selected value is rejected.
		{name: "out of range", values: []string{"9223372036854775808"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := grpc_metadata.NewIncomingContext(context.Background(), grpc_metadata.MD{
				types.AUTHORIZATION_KEY: {"session"},
				types.AUTH_KEY:          {"11"},
				types.ORGANIZATION_KEY:  test.values,
			})
			unaryCalled := false
			_, err := NewUserUnaryMiddleware(userResolver, authenticationMiddlewareTestLogger)(ctx, nil, &grpc.UnaryServerInfo{}, func(context.Context, any) (any, error) {
				unaryCalled = true
				return nil, nil
			})
			streamCalled := false
			streamErr := NewUserStreamMiddleware(userResolver, authenticationMiddlewareTestLogger)(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{}, func(any, grpc.ServerStream) error {
				streamCalled = true
				return nil
			})
			if test.wantAuthorized {
				if err != nil || streamErr != nil || !unaryCalled || !streamCalled || userSource.organizationID != test.wantID {
					t.Fatalf("unary = %v stream = %v called = %v/%v organization = %d", err, streamErr, unaryCalled, streamCalled, userSource.organizationID)
				}
			} else if status.Code(err) != codes.Unauthenticated || status.Code(streamErr) != codes.Unauthenticated || unaryCalled || streamCalled {
				t.Fatalf("unary = %v stream = %v called = %v/%v", status.Code(err), status.Code(streamErr), unaryCalled, streamCalled)
			}
		})
	}
}

func TestUserGRPCSelectsOptionalProject(t *testing.T) {
	userSource := &grpcUserSource{}
	userResolver := resolver.NewUserPrincipalResolver(userSource)
	ctx := grpc_metadata.NewIncomingContext(context.Background(), grpc_metadata.Pairs(
		types.AUTHORIZATION_KEY, "session",
		types.AUTH_KEY, "11",
		types.PROJECT_KEY, " ",
	))

	// Case: unary authentication ignores a blank optional Project selector.
	_, err := NewUserUnaryMiddleware(userResolver, authenticationMiddlewareTestLogger)(ctx, nil, &grpc.UnaryServerInfo{}, func(ctx context.Context, _ any) (any, error) {
		value, exists := Principal(ctx)
		if !exists || value.Tenant().ProjectID != 0 {
			t.Fatalf("unary principal = %v tenant = %+v", exists, value.Tenant())
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Case: streaming authentication ignores a blank optional Project selector.
	err = NewUserStreamMiddleware(userResolver, authenticationMiddlewareTestLogger)(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{}, func(_ any, stream grpc.ServerStream) error {
		value, exists := Principal(stream.Context())
		if !exists || value.Tenant().ProjectID != 0 {
			t.Fatalf("stream principal = %v tenant = %+v", exists, value.Tenant())
		}
		return nil
	})
	if err != nil || userSource.calls != 2 {
		t.Fatalf("stream error = %v resolver calls = %d", err, userSource.calls)
	}

	ctx = grpc_metadata.NewIncomingContext(context.Background(), grpc_metadata.MD{
		types.AUTHORIZATION_KEY: {"session"},
		types.AUTH_KEY:          {"11"},
		types.PROJECT_KEY:       {"9", "10"},
	})

	// Case: unary authentication uses the first repeated optional Project selector.
	_, err = NewUserUnaryMiddleware(userResolver, authenticationMiddlewareTestLogger)(ctx, nil, &grpc.UnaryServerInfo{}, func(ctx context.Context, _ any) (any, error) {
		value, exists := Principal(ctx)
		if !exists || value.Tenant().ProjectID != 9 {
			t.Fatalf("unary principal = %v tenant = %+v", exists, value.Tenant())
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Case: streaming authentication uses the first repeated optional Project selector.
	err = NewUserStreamMiddleware(userResolver, authenticationMiddlewareTestLogger)(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{}, func(_ any, stream grpc.ServerStream) error {
		value, exists := Principal(stream.Context())
		if !exists || value.Tenant().ProjectID != 9 {
			t.Fatalf("stream principal = %v tenant = %+v", exists, value.Tenant())
		}
		return nil
	})
	if err != nil || userSource.calls != 4 {
		t.Fatalf("stream error = %v resolver calls = %d", err, userSource.calls)
	}
}

func TestUserGRPCSkipsOrganizationSelectionWithoutUserCredential(t *testing.T) {
	fixtures := grpcAuthenticationFixtures(t)
	user := fixtures[len(fixtures)-1]
	selection := grpc_metadata.Pairs(types.ORGANIZATION_KEY, "7")
	type credentialCase struct {
		name       string
		metadata   grpc_metadata.MD
		middleware grpc.UnaryServerInterceptor
	}
	cases := []credentialCase{
		{name: "selection only", metadata: selection, middleware: user.unary},
	}
	for _, family := range fixtures[:len(fixtures)-1] {
		cases = append(cases,
			credentialCase{name: family.name + " before user", metadata: grpc_metadata.Join(selection, family.valid), middleware: grpcUnaryChain(family.unary, user.unary)},
			credentialCase{name: "user before " + family.name, metadata: grpc_metadata.Join(selection, family.valid), middleware: grpcUnaryChain(user.unary, family.unary)},
		)
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			called := false
			ctx := grpc_metadata.NewIncomingContext(context.Background(), test.metadata)
			if _, err := test.middleware(ctx, nil, &grpc.UnaryServerInfo{}, func(context.Context, any) (any, error) {
				called = true
				return nil, nil
			}); err != nil || !called {
				t.Fatalf("error = %v, called = %v", err, called)
			}
		})
	}
}

func TestUserGRPCPreservesDirectProjectPrincipalWithSDKIdentifier(t *testing.T) {
	projectSource := &grpcProjectSource{}
	userSource := &grpcUserSource{}
	unary := grpcUnaryChain(
		NewProjectUnaryMiddleware(resolver.NewProjectPrincipalResolver(projectSource), authenticationMiddlewareTestLogger),
		NewUserUnaryMiddleware(resolver.NewUserPrincipalResolver(userSource), authenticationMiddlewareTestLogger),
	)
	stream := grpcStreamChain(
		NewProjectStreamMiddleware(resolver.NewProjectPrincipalResolver(projectSource), authenticationMiddlewareTestLogger),
		NewUserStreamMiddleware(resolver.NewUserPrincipalResolver(userSource), authenticationMiddlewareTestLogger),
	)
	metadata := grpc_metadata.Pairs(types.PROJECT_SCOPE_KEY, "rpd-prj-project", types.AUTH_KEY, "public-user")

	ctx := grpc_metadata.NewIncomingContext(context.Background(), metadata)
	_, err := unary(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test.SDK/Unary"}, func(ctx context.Context, _ any) (any, error) {
		value, exists := Principal(ctx)
		_, delegated := value.Actor()
		if !exists || delegated || value.Subject().Type != principal_authentication.IdentityProjectCredential ||
			value.Proof().Method != principal_authentication.AuthenticationProjectCredential {
			t.Fatalf("project principal = %+v, exists %v, delegated %v", value.Subject(), exists, delegated)
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx = grpc_metadata.NewIncomingContext(context.Background(), metadata)
	err = stream(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: "/test.SDK/Stream"}, func(_ any, stream grpc.ServerStream) error {
		value, exists := Principal(stream.Context())
		_, delegated := value.Actor()
		if !exists || delegated || value.Subject().Type != principal_authentication.IdentityProjectCredential ||
			value.Proof().Method != principal_authentication.AuthenticationProjectCredential {
			t.Fatalf("project principal = %+v, exists %v, delegated %v", value.Subject(), exists, delegated)
		}
		return nil
	})
	if err != nil || projectSource.calls != 2 || userSource.calls != 0 {
		t.Fatalf("stream error %v project resolver %d user resolver %d", err, projectSource.calls, userSource.calls)
	}
}

func TestUserGRPCSkipsIncompleteCredentialsAndPreservesExistingPrincipal(t *testing.T) {
	direct := grpcProjectPrincipal(t)
	delegated := grpcDelegatedProjectPrincipal(t)
	tests := []struct {
		name        string
		caseComment string
		attached    *principal_authentication.Principal
		metadata    grpc_metadata.MD
	}{
		{name: "delegated project subject", caseComment: "An existing delegated Principal bypasses User authentication.", attached: &delegated, metadata: grpc_metadata.Pairs(types.AUTH_KEY, "public-user")},
		{name: "partial user without project", caseComment: "An identifier without authorization is incomplete and passes to policy.", metadata: grpc_metadata.Pairs(types.AUTH_KEY, "public-user")},
		{name: "blank identifier", caseComment: "A blank identifier is incomplete and passes to policy.", attached: &direct, metadata: grpc_metadata.Pairs(types.AUTH_KEY, " ")},
		{name: "duplicate identifier", caseComment: "Duplicate identifiers cannot replace an existing Principal.", attached: &direct, metadata: grpc_metadata.MD{types.AUTH_KEY: {"one", "two"}}},
		{name: "blank authorization", caseComment: "Blank authorization cannot replace an existing Principal.", attached: &direct, metadata: grpc_metadata.Pairs(types.AUTH_KEY, "public-user", types.AUTHORIZATION_KEY, " ")},
		{name: "duplicate authorization", caseComment: "Duplicate authorization values cannot replace an existing Principal.", attached: &direct, metadata: grpc_metadata.MD{types.AUTH_KEY: {"11"}, types.AUTHORIZATION_KEY: {"one", "two"}}},
		{name: "complete user credential", caseComment: "A complete later credential cannot replace the first Principal.", attached: &direct, metadata: grpc_metadata.Pairs(types.AUTH_KEY, "11", types.AUTHORIZATION_KEY, "session")},
		{name: "organization selector", caseComment: "A tenant selector without a complete User credential cannot replace a Principal.", attached: &direct, metadata: grpc_metadata.Pairs(types.AUTH_KEY, "public-user", types.ORGANIZATION_KEY, "7")},
		{name: "project selector", caseComment: "A Project selector without a complete User credential cannot replace a Principal.", attached: &direct, metadata: grpc_metadata.Pairs(types.AUTH_KEY, "public-user", types.PROJECT_KEY, "9")},
	}

	userSource := &grpcUserSource{}
	unary := NewUserUnaryMiddleware(resolver.NewUserPrincipalResolver(userSource), authenticationMiddlewareTestLogger)
	stream := NewUserStreamMiddleware(resolver.NewUserPrincipalResolver(userSource), authenticationMiddlewareTestLogger)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.caseComment)
			base := context.Background()
			if test.attached != nil {
				var err error
				base, err = ContextWithPrincipal(base, *test.attached)
				if err != nil {
					t.Fatal(err)
				}
			}
			ctx := grpc_metadata.NewIncomingContext(base, test.metadata)
			unaryCalled := false
			if _, err := unary(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test.SDK/Denied"}, func(context.Context, any) (any, error) {
				unaryCalled = true
				return nil, nil
			}); err != nil || !unaryCalled {
				t.Fatalf("unary error = %v, called = %v", err, unaryCalled)
			}
			streamCalled := false
			if err := stream(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: "/test.SDK/Denied"}, func(any, grpc.ServerStream) error {
				streamCalled = true
				return nil
			}); err != nil || !streamCalled {
				t.Fatalf("stream error = %v, called = %v", err, streamCalled)
			}
		})
	}
	if userSource.calls != 0 {
		t.Fatalf("user resolver calls = %d", userSource.calls)
	}
}

func TestUserGRPCAuthenticationLogsEveryNonContextDenial(t *testing.T) {
	principalResolver := resolver.NewUserPrincipalResolver(&grpcUserSource{})
	logDirectory := t.TempDir()
	logger, err := commons.NewApplicationLogger(
		commons.Name("user-grpc-denials"),
		commons.Path(logDirectory),
		commons.EnableConsole(false),
		commons.EnableFile(true),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Sync()

	validToken := "user-secret-value"
	cases := []struct {
		name     string
		stream   bool
		shadowed bool
		metadata grpc_metadata.MD
	}{
		{name: "unary invalid project", metadata: grpc_metadata.Pairs(types.AUTHORIZATION_KEY, validToken, types.AUTH_KEY, "11", types.PROJECT_KEY, "invalid")},
		{name: "unary attachment conflict", shadowed: true, metadata: grpc_metadata.Pairs(types.AUTHORIZATION_KEY, validToken, types.AUTH_KEY, "11")},
		{name: "stream invalid user", stream: true, metadata: grpc_metadata.Pairs(types.AUTHORIZATION_KEY, validToken, types.AUTH_KEY, "invalid")},
		{name: "stream invalid project", stream: true, metadata: grpc_metadata.Pairs(types.AUTHORIZATION_KEY, validToken, types.AUTH_KEY, "11", types.PROJECT_KEY, "invalid")},
		{name: "stream attachment conflict", stream: true, shadowed: true, metadata: grpc_metadata.Pairs(types.AUTHORIZATION_KEY, validToken, types.AUTH_KEY, "11")},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			if test.shadowed {
				ctx = contextWithoutPrincipal(ctx)
			}
			ctx = grpc_metadata.NewIncomingContext(ctx, test.metadata)
			if test.stream {
				err := NewUserStreamMiddleware(principalResolver, logger)(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: "/test.User/Denied"}, func(any, grpc.ServerStream) error {
					t.Fatal("denied stream reached handler")
					return nil
				})
				if status.Code(err) != codes.Unauthenticated {
					t.Fatalf("code = %v", status.Code(err))
				}
				return
			}
			_, err := NewUserUnaryMiddleware(principalResolver, logger)(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test.User/Denied"}, func(context.Context, any) (any, error) {
				t.Fatal("denied unary request reached handler")
				return nil, nil
			})
			if status.Code(err) != codes.Unauthenticated {
				t.Fatalf("code = %v", status.Code(err))
			}
		})
	}

	if err := logger.Sync(); err != nil {
		t.Fatal(err)
	}
	logOutput, err := os.ReadFile(filepath.Join(logDirectory, "user-grpc-denials.log"))
	if err != nil {
		t.Fatal(err)
	}
	const denial = "user authentication rejected for route /test.User/Denied"
	if count := strings.Count(string(logOutput), denial); count != len(cases) {
		t.Fatalf("denial log count = %d, want %d", count, len(cases))
	}
	if strings.Contains(string(logOutput), validToken) {
		t.Fatal("denial log contains credential value")
	}
}

func TestServiceGRPCAuthenticationDirectAndDelegated(t *testing.T) {
	key := bytes.Repeat([]byte{1}, sha256.Size)
	issuer, err := authentication_jwt.NewIssuer("web-api", key)
	if err != nil {
		t.Fatal(err)
	}
	principalResolver := resolver.NewServicePrincipalResolver("web-api", key)
	var directAssertion string
	for _, subject := range []principal_authentication.Identity{
		{Type: principal_authentication.IdentityService, ID: 71, Issuer: "workflow-api"},
		{Type: principal_authentication.IdentityUser, ID: 11},
	} {
		assertion, err := issuer.Issue(subject, principal_authentication.Tenant{OrganizationID: 7}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if subject.Type == principal_authentication.IdentityService {
			directAssertion = assertion
		}
		ctx := grpc_metadata.NewIncomingContext(context.Background(), grpc_metadata.Pairs(types.SERVICE_SCOPE_KEY, assertion))
		_, err = NewServiceUnaryMiddleware(principalResolver, authenticationMiddlewareTestLogger)(ctx, nil, &grpc.UnaryServerInfo{}, func(ctx context.Context, _ any) (any, error) {
			value, exists := Principal(ctx)
			wantSubject := subject
			if subject.Type == principal_authentication.IdentityService {
				wantSubject = principal_authentication.Identity{Type: principal_authentication.IdentityService, ID: 1, Issuer: "internal"}
			}
			if !exists || value.Subject() != wantSubject || value.Proof().Reference.Value == "" {
				t.Fatalf("service principal = %+v, %v", value.Subject(), exists)
			}
			return nil, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	streamContext := grpc_metadata.NewIncomingContext(context.Background(), grpc_metadata.Pairs(types.SERVICE_SCOPE_KEY, directAssertion))
	if err := NewServiceStreamMiddleware(principalResolver, authenticationMiddlewareTestLogger)(nil, &grpcChainServerStream{ctx: streamContext}, &grpc.StreamServerInfo{}, func(_ any, stream grpc.ServerStream) error {
		value, exists := Principal(stream.Context())
		if !exists || value.Subject().Type != principal_authentication.IdentityService {
			t.Fatalf("service stream principal = %+v, %v", value.Subject(), exists)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	legacy := grpc_metadata.NewIncomingContext(context.Background(), grpc_metadata.Pairs(types.SERVICE_SCOPE_KEY, "legacy-token"))
	if _, err := NewServiceUnaryMiddleware(principalResolver, authenticationMiddlewareTestLogger)(legacy, nil, &grpc.UnaryServerInfo{}, func(context.Context, any) (any, error) {
		t.Fatal("legacy token reached handler")
		return nil, nil
	}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("legacy token code = %v", status.Code(err))
	}
}

func TestPolicyGRPCAuthentication(t *testing.T) {
	const (
		publicRoute       = "/test.Policy/Public"
		protectedRoute    = "/test.Policy/Protected"
		disabledRoute     = "/test.Policy/Disabled"
		unauthorizedRoute = "/test.Policy/Unauthorized"
	)
	policy := grpcServicePolicy{policies: map[string]authorizer.RoutePolicy{
		publicRoute: {Authorization: authorizer.AuthorizationPublic},
		protectedRoute: {
			Authorization: authorizer.AuthorizationPermission,
			Actors:        []principal_authentication.IdentityType{principal_authentication.IdentityUser},
			Context:       authorizer.ContextOrganization,
			Permissions:   []principal_authentication.PermissionKey{"organization.user.read"},
		},
		disabledRoute: {Authorization: authorizer.AuthorizationDisabled},
		unauthorizedRoute: {
			Authorization: authorizer.AuthorizationPermission,
			Actors:        []principal_authentication.IdentityType{principal_authentication.IdentityUser},
			Context:       authorizer.ContextOrganization,
			Permissions:   []principal_authentication.PermissionKey{"organization.billing.read"},
		},
	}}

	withPrincipal, err := ContextWithPrincipal(context.Background(), grpcUserPrincipal(t))
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewPolicyUnaryMiddleware(policy, authenticationMiddlewareTestLogger)(withPrincipal, nil, &grpc.UnaryServerInfo{FullMethod: publicRoute}, func(ctx context.Context, _ any) (any, error) {
		if _, exists := Principal(ctx); exists {
			t.Fatal("public principal was visible")
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewPolicyUnaryMiddleware(policy, authenticationMiddlewareTestLogger)(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: protectedRoute}, func(context.Context, any) (any, error) {
		t.Fatal("missing principal reached handler")
		return nil, nil
	}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("missing principal code = %v", status.Code(err))
	}
	if _, err := NewPolicyUnaryMiddleware(policy, authenticationMiddlewareTestLogger)(withPrincipal, nil, &grpc.UnaryServerInfo{FullMethod: protectedRoute}, func(context.Context, any) (any, error) {
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewPolicyUnaryMiddleware(policy, authenticationMiddlewareTestLogger)(withPrincipal, nil, &grpc.UnaryServerInfo{FullMethod: disabledRoute}, func(context.Context, any) (any, error) {
		t.Fatal("disabled route reached handler")
		return nil, nil
	}); status.Code(err) != codes.Unavailable {
		t.Fatalf("disabled code = %v", status.Code(err))
	}
	if _, err := NewPolicyUnaryMiddleware(policy, authenticationMiddlewareTestLogger)(withPrincipal, nil, &grpc.UnaryServerInfo{FullMethod: "/test.Policy/Unknown"}, func(context.Context, any) (any, error) {
		t.Fatal("unknown route reached handler")
		return nil, nil
	}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("unknown code = %v", status.Code(err))
	}
	if _, err := NewPolicyUnaryMiddleware(nil, authenticationMiddlewareTestLogger)(withPrincipal, nil, &grpc.UnaryServerInfo{FullMethod: protectedRoute}, func(context.Context, any) (any, error) {
		t.Fatal("nil policy reached handler")
		return nil, nil
	}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("nil policy code = %v", status.Code(err))
	}

	stream := &grpcChainServerStream{ctx: withPrincipal}
	if err := NewPolicyStreamMiddleware(policy, authenticationMiddlewareTestLogger)(nil, stream, &grpc.StreamServerInfo{FullMethod: publicRoute}, func(_ any, stream grpc.ServerStream) error {
		if _, exists := Principal(stream.Context()); exists {
			t.Fatal("public stream principal was visible")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name       string
		policy     ServicePolicy
		ctx        context.Context
		route      string
		code       codes.Code
		handlerRan bool
	}{
		{name: "protected", policy: policy, ctx: withPrincipal, route: protectedRoute, code: codes.OK, handlerRan: true},
		{name: "missing principal", policy: policy, ctx: context.Background(), route: protectedRoute, code: codes.Unauthenticated},
		{name: "disabled", policy: policy, ctx: withPrincipal, route: disabledRoute, code: codes.Unavailable},
		{name: "unknown", policy: policy, ctx: withPrincipal, route: "/test.Policy/Unknown", code: codes.PermissionDenied},
		{name: "unauthorized", policy: policy, ctx: withPrincipal, route: unauthorizedRoute, code: codes.PermissionDenied},
		{name: "nil policy", ctx: withPrincipal, route: protectedRoute, code: codes.PermissionDenied},
	} {
		t.Run("stream "+test.name, func(t *testing.T) {
			handlerRan := false
			err := NewPolicyStreamMiddleware(test.policy, authenticationMiddlewareTestLogger)(nil, &grpcChainServerStream{ctx: test.ctx}, &grpc.StreamServerInfo{FullMethod: test.route}, func(any, grpc.ServerStream) error {
				handlerRan = true
				return nil
			})
			if status.Code(err) != test.code || handlerRan != test.handlerRan {
				t.Fatalf("code = %v, handler ran = %v", status.Code(err), handlerRan)
			}
		})
	}
}

func TestGRPCPolicyMiddlewareLogsDisabledRoute(t *testing.T) {
	logDirectory := t.TempDir()
	logger, err := commons.NewApplicationLogger(
		commons.Name("grpc-policy-disabled"),
		commons.Path(logDirectory),
		commons.EnableConsole(false),
		commons.EnableFile(true),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Sync()
	const route = "/test.Policy/Disabled"
	policy := &grpcServicePolicy{policies: map[string]authorizer.RoutePolicy{
		route: {Authorization: authorizer.AuthorizationDisabled},
	}}
	if _, err := NewPolicyUnaryMiddleware(policy, logger)(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: route}, func(context.Context, any) (any, error) {
		t.Fatal("disabled unary route reached handler")
		return nil, nil
	}); status.Code(err) != codes.Unavailable {
		t.Fatalf("unary code = %v", status.Code(err))
	}
	if err := NewPolicyStreamMiddleware(policy, logger)(nil, &grpcChainServerStream{ctx: context.Background()}, &grpc.StreamServerInfo{FullMethod: route}, func(any, grpc.ServerStream) error {
		t.Fatal("disabled stream route reached handler")
		return nil
	}); status.Code(err) != codes.Unavailable {
		t.Fatalf("stream code = %v", status.Code(err))
	}
	if err := logger.Sync(); err != nil {
		t.Fatal(err)
	}
	logOutput, err := os.ReadFile(filepath.Join(logDirectory, "grpc-policy-disabled.log"))
	if err != nil {
		t.Fatal(err)
	}
	const message = "principal authorization disabled for route " + route
	if count := strings.Count(string(logOutput), message); count != 2 {
		t.Fatalf("disabled log count = %d, want 2", count)
	}
}

// TestPolicyGRPCStatusMatrix documents authentication and policy precedence in the interceptor owner.
func TestPolicyGRPCStatusMatrix(t *testing.T) {
	const registeredRoute = "/grpc.health.v1.Health/Check"
	protectedPolicy := authorizer.RoutePolicy{
		Authorization: authorizer.AuthorizationPermission,
		Actors:        []principal_authentication.IdentityType{principal_authentication.IdentityUser},
		Context:       authorizer.ContextOrganization,
		Permissions:   []principal_authentication.PermissionKey{"organization.user.read"},
	}
	newServer := func(routePolicy *authorizer.RoutePolicy) *grpc.Server {
		policies := map[string]authorizer.RoutePolicy{}
		if routePolicy != nil {
			policies[registeredRoute] = *routePolicy
		}
		projectResolver := resolver.NewProjectPrincipalResolver(&grpcProjectSource{})
		server := grpc.NewServer(grpc.ChainUnaryInterceptor(
			NewProjectUnaryMiddleware(projectResolver, authenticationMiddlewareTestLogger),
			NewPolicyUnaryMiddleware(&grpcServicePolicy{policies: policies}, authenticationMiddlewareTestLogger),
		))
		healthpb.RegisterHealthServer(server, health.NewServer())
		return server
	}

	tests := []struct {
		name             string
		route            string
		policy           *authorizer.RoutePolicy
		malformedProject bool
		want             codes.Code
	}{
		// Case: a registered public route with no credential reaches its handler.
		{name: "public", route: registeredRoute, policy: &authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPublic}, want: codes.OK},
		// Case: a registered protected route with no credential fails as unauthenticated.
		{name: "protected", route: registeredRoute, policy: &protectedPolicy, want: codes.Unauthenticated},
		// Case: a registered disabled route with no credential reports service unavailability.
		{name: "disabled", route: registeredRoute, policy: &authorizer.RoutePolicy{Authorization: authorizer.AuthorizationDisabled}, want: codes.Unavailable},
		// Case: a registered route missing from the catalog fails closed as permission denied.
		{name: "missing policy", route: registeredRoute, want: codes.PermissionDenied},
		// Case: malformed supplied credentials fail before a public route policy is evaluated.
		{name: "invalid credential on public", route: registeredRoute, policy: &authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPublic}, malformedProject: true, want: codes.Unauthenticated},
		// Case: malformed supplied credentials fail before a disabled route policy is evaluated.
		{name: "invalid credential on disabled", route: registeredRoute, policy: &authorizer.RoutePolicy{Authorization: authorizer.AuthorizationDisabled}, malformedProject: true, want: codes.Unauthenticated},
		// Case: a transport-unknown method never enters authentication or policy middleware.
		{name: "unknown method", route: "/missing.Service/Call", malformedProject: true, want: codes.Unimplemented},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			listener := bufconn.Listen(1024 * 1024)
			server := newServer(test.policy)
			go func() {
				_ = server.Serve(listener)
			}()
			t.Cleanup(func() {
				server.Stop()
				_ = listener.Close()
			})
			connection, err := grpc.NewClient(
				"passthrough:///policy-transport-test",
				grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }),
				grpc.WithTransportCredentials(insecure.NewCredentials()),
			)
			if err != nil {
				t.Fatal(err)
			}
			defer connection.Close()
			ctx := context.Background()
			if test.malformedProject {
				ctx = grpc_metadata.NewOutgoingContext(ctx, grpc_metadata.Pairs(types.PROJECT_SCOPE_KEY, types.PROJECT_KEY_PREFIX))
			}
			var errCall error
			if test.route == registeredRoute {
				_, errCall = healthpb.NewHealthClient(connection).Check(ctx, &healthpb.HealthCheckRequest{})
			} else {
				errCall = connection.Invoke(ctx, test.route, &emptypb.Empty{}, &emptypb.Empty{})
			}
			if status.Code(errCall) != test.want {
				t.Fatalf("code = %v, want %v", status.Code(errCall), test.want)
			}
		})
	}
}

func TestGRPCAuthenticationFamiliesRejectInvalidRequests(t *testing.T) {
	for _, fixture := range grpcAuthenticationFixtures(t) {
		fixture := fixture
		t.Run(fixture.name, func(t *testing.T) {
			malformedCode := codes.OK
			if fixture.malformedComplete {
				malformedCode = codes.Unauthenticated
			}
			t.Run("unary", func(t *testing.T) {
				called := false
				before := 0
				if fixture.calls != nil {
					before = fixture.calls()
				}
				_, err := fixture.unary(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/test.Authentication/Absent"}, func(context.Context, any) (any, error) {
					called = true
					return nil, nil
				})
				if err != nil || !called || fixture.calls != nil && fixture.calls() != before {
					t.Fatalf("absent error = %v, called = %v", err, called)
				}

				for _, request := range []struct {
					name     string
					metadata grpc_metadata.MD
					reject   bool
					code     codes.Code
					resolved bool
					handled  bool
				}{
					{name: "malformed", metadata: fixture.malformed, code: malformedCode, handled: !fixture.malformedComplete},
					{name: "rejected", metadata: fixture.rejected, reject: true, code: codes.Unauthenticated, resolved: fixture.calls != nil},
				} {
					t.Run(request.name, func(t *testing.T) {
						if fixture.reject != nil {
							fixture.reject(request.reject)
							defer fixture.reject(false)
						}
						before := 0
						if fixture.calls != nil {
							before = fixture.calls()
						}
						ctx := grpc_metadata.NewIncomingContext(context.Background(), request.metadata)
						handled := false
						_, err := fixture.unary(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test.Authentication/Rejected"}, func(context.Context, any) (any, error) {
							handled = true
							return nil, nil
						})
						if status.Code(err) != request.code || handled != request.handled {
							t.Fatalf("code = %v, want %v, handled = %v, want %v", status.Code(err), request.code, handled, request.handled)
						}
						if fixture.calls != nil {
							want := before
							if request.resolved {
								want++
							}
							if fixture.calls() != want {
								t.Fatalf("resolver calls = %d, want %d", fixture.calls(), want)
							}
						}
					})
				}

				for _, request := range []struct {
					name string
					ctx  func() (context.Context, context.CancelFunc)
					code codes.Code
				}{
					{
						name: "canceled", code: codes.Canceled,
						ctx: func() (context.Context, context.CancelFunc) {
							ctx, cancel := context.WithCancel(context.Background())
							cancel()
							return ctx, func() {}
						},
					},
					{
						name: "deadline", code: codes.DeadlineExceeded,
						ctx: func() (context.Context, context.CancelFunc) {
							return context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
						},
					},
				} {
					t.Run(request.name, func(t *testing.T) {
						ctx, cancel := request.ctx()
						defer cancel()
						ctx = grpc_metadata.NewIncomingContext(ctx, fixture.valid)
						before := 0
						if fixture.calls != nil {
							before = fixture.calls()
						}
						_, err := fixture.unary(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test.Authentication/Canceled"}, func(context.Context, any) (any, error) {
							t.Fatal("canceled request reached unary handler")
							return nil, nil
						})
						if status.Code(err) != request.code {
							t.Fatalf("code = %v, want %v", status.Code(err), request.code)
						}
						if fixture.calls != nil && fixture.calls() != before {
							t.Fatalf("resolver calls = %d, want %d", fixture.calls(), before)
						}
					})
				}
			})

			t.Run("stream", func(t *testing.T) {
				called := false
				before := 0
				if fixture.calls != nil {
					before = fixture.calls()
				}
				err := fixture.stream(nil, &grpcChainServerStream{ctx: context.Background()}, &grpc.StreamServerInfo{FullMethod: "/test.Authentication/Absent"}, func(any, grpc.ServerStream) error {
					called = true
					return nil
				})
				if err != nil || !called || fixture.calls != nil && fixture.calls() != before {
					t.Fatalf("absent error = %v, called = %v", err, called)
				}

				for _, request := range []struct {
					name     string
					metadata grpc_metadata.MD
					reject   bool
					resolved bool
					code     codes.Code
					handled  bool
				}{
					{name: "malformed", metadata: fixture.malformed, code: malformedCode, handled: !fixture.malformedComplete},
					{name: "rejected", metadata: fixture.rejected, reject: true, resolved: fixture.calls != nil, code: codes.Unauthenticated},
				} {
					t.Run(request.name, func(t *testing.T) {
						if fixture.reject != nil {
							fixture.reject(request.reject)
							defer fixture.reject(false)
						}
						before := 0
						if fixture.calls != nil {
							before = fixture.calls()
						}
						ctx := grpc_metadata.NewIncomingContext(context.Background(), request.metadata)
						handled := false
						err := fixture.stream(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: "/test.Authentication/Rejected"}, func(any, grpc.ServerStream) error {
							handled = true
							return nil
						})
						if status.Code(err) != request.code || handled != request.handled {
							t.Fatalf("code = %v, want %v, handled = %v, want %v", status.Code(err), request.code, handled, request.handled)
						}
						if fixture.calls != nil {
							want := before
							if request.resolved {
								want++
							}
							if fixture.calls() != want {
								t.Fatalf("resolver calls = %d, want %d", fixture.calls(), want)
							}
						}
					})
				}

				for _, request := range []struct {
					name string
					ctx  func() (context.Context, context.CancelFunc)
					code codes.Code
				}{
					{
						name: "canceled", code: codes.Canceled,
						ctx: func() (context.Context, context.CancelFunc) {
							ctx, cancel := context.WithCancel(context.Background())
							cancel()
							return ctx, func() {}
						},
					},
					{
						name: "deadline", code: codes.DeadlineExceeded,
						ctx: func() (context.Context, context.CancelFunc) {
							return context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
						},
					},
				} {
					t.Run(request.name, func(t *testing.T) {
						ctx, cancel := request.ctx()
						defer cancel()
						ctx = grpc_metadata.NewIncomingContext(ctx, fixture.valid)
						before := 0
						if fixture.calls != nil {
							before = fixture.calls()
						}
						err := fixture.stream(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: "/test.Authentication/Canceled"}, func(any, grpc.ServerStream) error {
							t.Fatal("canceled request reached stream handler")
							return nil
						})
						if status.Code(err) != request.code {
							t.Fatalf("code = %v, want %v", status.Code(err), request.code)
						}
						if fixture.calls != nil && fixture.calls() != before {
							t.Fatalf("resolver calls = %d, want %d", fixture.calls(), before)
						}
					})
				}
			})
		})
	}
}

func TestGRPCAuthenticationChainUsesFirstCompleteCredential(t *testing.T) {
	fixtures := grpcAuthenticationFixtures(t)
	for firstIndex, first := range fixtures {
		for secondIndex, second := range fixtures {
			if firstIndex == secondIndex {
				continue
			}
			name := first.name + "_then_" + second.name
			metadata := grpc_metadata.Join(first.valid, second.valid)
			t.Run(name+"_unary", func(t *testing.T) {
				firstBefore, secondBefore := 0, 0
				if first.calls != nil {
					firstBefore = first.calls()
				}
				if second.calls != nil {
					secondBefore = second.calls()
				}
				called := false
				ctx := grpc_metadata.NewIncomingContext(context.Background(), metadata)
				_, err := grpcUnaryChain(first.unary, second.unary)(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test.Authentication/Conflict"}, func(context.Context, any) (any, error) {
					called = true
					return nil, nil
				})
				if status.Code(err) != codes.OK || !called {
					t.Fatalf("code = %v, called = %v", status.Code(err), called)
				}
				if first.calls != nil && first.calls() != firstBefore+1 {
					t.Fatalf("first resolver calls = %d, want %d", first.calls(), firstBefore+1)
				}
				if second.calls != nil && second.calls() != secondBefore {
					t.Fatalf("second resolver calls = %d, want %d", second.calls(), secondBefore)
				}
			})

			t.Run(name+"_stream", func(t *testing.T) {
				firstBefore, secondBefore := 0, 0
				if first.calls != nil {
					firstBefore = first.calls()
				}
				if second.calls != nil {
					secondBefore = second.calls()
				}
				called := false
				ctx := grpc_metadata.NewIncomingContext(context.Background(), metadata)
				err := grpcStreamChain(first.stream, second.stream)(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: "/test.Authentication/Conflict"}, func(any, grpc.ServerStream) error {
					called = true
					return nil
				})
				if status.Code(err) != codes.OK || !called {
					t.Fatalf("code = %v, called = %v", status.Code(err), called)
				}
				if first.calls != nil && first.calls() != firstBefore+1 {
					t.Fatalf("first resolver calls = %d, want %d", first.calls(), firstBefore+1)
				}
				if second.calls != nil && second.calls() != secondBefore {
					t.Fatalf("second resolver calls = %d, want %d", second.calls(), secondBefore)
				}
			})
		}
	}
}

func TestGRPCAuthenticationRunsBeforePolicy(t *testing.T) {
	const (
		publicRoute   = "/test.Precedence/Public"
		disabledRoute = "/test.Precedence/Disabled"
		unknownRoute  = "/test.Precedence/Unknown"
	)
	policy := grpcServicePolicy{policies: map[string]authorizer.RoutePolicy{
		publicRoute:   {Authorization: authorizer.AuthorizationPublic},
		disabledRoute: {Authorization: authorizer.AuthorizationDisabled},
	}}
	source := &grpcProjectSource{}
	principalResolver := resolver.NewProjectPrincipalResolver(source)
	malformed := grpc_metadata.Pairs(types.PROJECT_SCOPE_KEY, types.PROJECT_KEY_PREFIX)
	for _, route := range []string{publicRoute, disabledRoute, unknownRoute} {
		t.Run(route+"_unary", func(t *testing.T) {
			called := false
			ctx := grpc_metadata.NewIncomingContext(context.Background(), malformed)
			_, err := grpcUnaryChain(NewProjectUnaryMiddleware(principalResolver, authenticationMiddlewareTestLogger), NewPolicyUnaryMiddleware(policy, authenticationMiddlewareTestLogger))(
				ctx, nil, &grpc.UnaryServerInfo{FullMethod: route}, func(context.Context, any) (any, error) {
					called = true
					return nil, nil
				},
			)
			if status.Code(err) != codes.Unauthenticated || called || source.calls != 0 {
				t.Fatalf("code = %v, called = %v, resolver calls = %d", status.Code(err), called, source.calls)
			}
		})
		t.Run(route+"_stream", func(t *testing.T) {
			called := false
			ctx := grpc_metadata.NewIncomingContext(context.Background(), malformed)
			err := grpcStreamChain(NewProjectStreamMiddleware(principalResolver, authenticationMiddlewareTestLogger), NewPolicyStreamMiddleware(policy, authenticationMiddlewareTestLogger))(
				nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: route}, func(any, grpc.ServerStream) error {
					called = true
					return nil
				},
			)
			if status.Code(err) != codes.Unauthenticated || called || source.calls != 0 {
				t.Fatalf("code = %v, called = %v, resolver calls = %d", status.Code(err), called, source.calls)
			}
		})
	}
}

func TestGRPCTypedNilDependenciesFailClosed(t *testing.T) {
	var projectResolver *resolver.ProjectPrincipalResolver
	var organizationResolver *resolver.OrganizationPrincipalResolver
	var serviceResolver *resolver.ServicePrincipalResolver
	var userResolver *resolver.UserPrincipalResolver
	interceptors := []struct {
		name       string
		unary      grpc.UnaryServerInterceptor
		stream     grpc.StreamServerInterceptor
		complete   grpc_metadata.MD
		incomplete grpc_metadata.MD
	}{
		{name: "project nil", unary: NewProjectUnaryMiddleware(nil, authenticationMiddlewareTestLogger), stream: NewProjectStreamMiddleware(nil, authenticationMiddlewareTestLogger), complete: grpc_metadata.Pairs(types.PROJECT_SCOPE_KEY, "rpd-prj-project"), incomplete: grpc_metadata.Pairs(types.PROJECT_SCOPE_KEY, " ")},
		{name: "project typed nil", unary: NewProjectUnaryMiddleware(projectResolver, authenticationMiddlewareTestLogger), stream: NewProjectStreamMiddleware(projectResolver, authenticationMiddlewareTestLogger), complete: grpc_metadata.Pairs(types.PROJECT_SCOPE_KEY, "rpd-prj-project"), incomplete: grpc_metadata.Pairs(types.PROJECT_SCOPE_KEY, " ")},
		{name: "organization nil", unary: NewOrganizationUnaryMiddleware(nil, authenticationMiddlewareTestLogger), stream: NewOrganizationStreamMiddleware(nil, authenticationMiddlewareTestLogger), complete: grpc_metadata.Pairs(types.ORG_SCOPE_KEY, "organization"), incomplete: grpc_metadata.Pairs(types.ORG_SCOPE_KEY, " ")},
		{name: "organization typed nil", unary: NewOrganizationUnaryMiddleware(organizationResolver, authenticationMiddlewareTestLogger), stream: NewOrganizationStreamMiddleware(organizationResolver, authenticationMiddlewareTestLogger), complete: grpc_metadata.Pairs(types.ORG_SCOPE_KEY, "organization"), incomplete: grpc_metadata.Pairs(types.ORG_SCOPE_KEY, " ")},
		{name: "service nil", unary: NewServiceUnaryMiddleware(nil, authenticationMiddlewareTestLogger), stream: NewServiceStreamMiddleware(nil, authenticationMiddlewareTestLogger), complete: grpc_metadata.Pairs(types.SERVICE_SCOPE_KEY, "assertion"), incomplete: grpc_metadata.Pairs(types.SERVICE_SCOPE_KEY, " ")},
		{name: "service typed nil", unary: NewServiceUnaryMiddleware(serviceResolver, authenticationMiddlewareTestLogger), stream: NewServiceStreamMiddleware(serviceResolver, authenticationMiddlewareTestLogger), complete: grpc_metadata.Pairs(types.SERVICE_SCOPE_KEY, "assertion"), incomplete: grpc_metadata.Pairs(types.SERVICE_SCOPE_KEY, " ")},
		{name: "user nil", unary: NewUserUnaryMiddleware(nil, authenticationMiddlewareTestLogger), stream: NewUserStreamMiddleware(nil, authenticationMiddlewareTestLogger), complete: grpc_metadata.Pairs(types.AUTHORIZATION_KEY, "session", types.AUTH_KEY, "11"), incomplete: grpc_metadata.Pairs(types.AUTHORIZATION_KEY, "session")},
		{name: "user typed nil", unary: NewUserUnaryMiddleware(userResolver, authenticationMiddlewareTestLogger), stream: NewUserStreamMiddleware(userResolver, authenticationMiddlewareTestLogger), complete: grpc_metadata.Pairs(types.AUTHORIZATION_KEY, "session", types.AUTH_KEY, "11"), incomplete: grpc_metadata.Pairs(types.AUTHORIZATION_KEY, "session")},
	}
	existing, err := ContextWithPrincipal(context.Background(), grpcUserPrincipal(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, interceptor := range interceptors {
		t.Run(interceptor.name, func(t *testing.T) {
			for name, base := range map[string]context.Context{"incomplete": context.Background(), "existing principal": existing} {
				metadata := interceptor.incomplete
				if name == "existing principal" {
					metadata = interceptor.complete
				}
				ctx := grpc_metadata.NewIncomingContext(base, metadata)
				unaryCalled := false
				if _, err := interceptor.unary(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test.TypedNil/Unary"}, func(context.Context, any) (any, error) {
					unaryCalled = true
					return nil, nil
				}); err != nil || !unaryCalled {
					t.Fatalf("%s unary error = %v, called = %v", name, err, unaryCalled)
				}
				streamCalled := false
				if err := interceptor.stream(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: "/test.TypedNil/Stream"}, func(any, grpc.ServerStream) error {
					streamCalled = true
					return nil
				}); err != nil || !streamCalled {
					t.Fatalf("%s stream error = %v, called = %v", name, err, streamCalled)
				}
			}

			ctx := grpc_metadata.NewIncomingContext(context.Background(), interceptor.complete)
			if _, err := interceptor.unary(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test.TypedNil/Unary"}, func(context.Context, any) (any, error) {
				t.Fatal("complete credential reached unary handler")
				return nil, nil
			}); status.Code(err) != codes.Unauthenticated {
				t.Fatalf("complete unary code = %v", status.Code(err))
			}
			if err := interceptor.stream(nil, &grpcChainServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: "/test.TypedNil/Stream"}, func(any, grpc.ServerStream) error {
				t.Fatal("complete credential reached stream handler")
				return nil
			}); status.Code(err) != codes.Unauthenticated {
				t.Fatalf("complete stream code = %v", status.Code(err))
			}
		})
	}

	var typedNilPolicy *grpcServicePolicy
	if _, err := NewPolicyUnaryMiddleware(typedNilPolicy, authenticationMiddlewareTestLogger)(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/test.TypedNil/Policy"}, func(context.Context, any) (any, error) {
		t.Fatal("typed-nil policy reached unary handler")
		return nil, nil
	}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("unary policy code = %v", status.Code(err))
	}
	if err := NewPolicyStreamMiddleware(typedNilPolicy, authenticationMiddlewareTestLogger)(nil, &grpcChainServerStream{ctx: context.Background()}, &grpc.StreamServerInfo{FullMethod: "/test.TypedNil/Policy"}, func(any, grpc.ServerStream) error {
		t.Fatal("typed-nil policy reached stream handler")
		return nil
	}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("stream policy code = %v", status.Code(err))
	}
}
