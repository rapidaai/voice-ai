// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package assistant_router

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"

	assistant_config "github.com/rapidaai/api/assistant-api/config"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/authentication/authorizer"
	"github.com/rapidaai/pkg/authentication/policy"
	rapida_client "github.com/rapidaai/pkg/clients/rapida"
	"github.com/rapidaai/pkg/commons"
)

func TestAssistantAuthorizationPolicyExactlyMatchesRegisteredRoutes(t *testing.T) {
	for _, withKnowledge := range []bool{false, true} {
		name := "without OpenSearch"
		if withKnowledge {
			name = "with OpenSearch"
		}
		t.Run(name, func(t *testing.T) {
			server := grpc.NewServer()
			engine := gin.New()
			configuration := &assistant_config.AssistantConfig{}
			logger, err := commons.NewApplicationLogger(commons.Level("error"), commons.Name("assistant-policy-test"))
			if err != nil {
				t.Fatal(err)
			}
			clients := &rapida_client.RapidaClient{}
			HealthCheckRoutes(configuration, engine, logger, nil)
			AssistantApiRoute(configuration, server, engine, logger, nil, nil, nil)
			AssistantDeploymentApiRoute(configuration, server, engine, logger, nil)
			AssistantConversationApiRoute(configuration, server, logger, nil, nil, nil, nil, clients)
			TalkApiRoute(configuration, engine, logger, nil, nil, nil, nil, clients)
			if withKnowledge {
				KnowledgeApiRoute(configuration, server, logger, nil, nil, nil, clients)
				DocumentApiRoute(configuration, server, logger, nil, nil, nil, clients)
			}

			authorizationPolicy, err := policy.NewAssistantAuthorizationPolicy()
			if err != nil {
				t.Fatal(err)
			}
			registeredGRPC := map[string]struct{}{}
			for service, information := range server.GetServiceInfo() {
				for _, method := range information.Methods {
					registeredGRPC["/"+service+"/"+method.Name] = struct{}{}
				}
			}
			expectedGRPC := make([]string, 0, len(authorizationPolicy.GRPCRoutes()))
			for _, route := range authorizationPolicy.GRPCRoutes() {
				isKnowledgeRoute := strings.HasPrefix(route, "/knowledge_api.KnowledgeService/") ||
					strings.HasPrefix(route, "/document_api.DocumentService/")
				if withKnowledge || !isKnowledgeRoute {
					expectedGRPC = append(expectedGRPC, route)
				}
			}
			if len(expectedGRPC) != len(registeredGRPC) {
				t.Errorf("gRPC policy routes = %d, registered routes = %d", len(expectedGRPC), len(registeredGRPC))
			}
			for _, route := range expectedGRPC {
				if _, exists := registeredGRPC[route]; !exists {
					t.Errorf("gRPC policy route %q is not registered", route)
				}
				delete(registeredGRPC, route)
			}
			for route := range registeredGRPC {
				t.Errorf("registered gRPC route %q has no policy", route)
			}

			registeredHTTP := map[string]struct{}{}
			for _, route := range engine.Routes() {
				registeredHTTP[route.Method+" "+route.Path] = struct{}{}
			}
			if len(authorizationPolicy.HTTPRoutes()) != len(registeredHTTP) {
				t.Errorf("HTTP policy routes = %d, registered routes = %d", len(authorizationPolicy.HTTPRoutes()), len(registeredHTTP))
			}
			for _, route := range authorizationPolicy.HTTPRoutes() {
				if _, exists := registeredHTTP[route]; !exists {
					t.Errorf("HTTP policy route %q is not registered", route)
				}
				delete(registeredHTTP, route)
			}
			for route := range registeredHTTP {
				t.Errorf("registered HTTP route %q has no policy", route)
			}
		})
	}
}

func TestAssistantAuthorizationPolicyRules(t *testing.T) {
	authorizationPolicy, err := policy.NewAssistantAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	rules := []struct {
		name        string
		caseComment string
		grpcRoutes  []string
		httpRoutes  []string
		want        authorizer.RoutePolicy
	}{
		// Case: deployment mutations require deployment-management authority.
		{name: "manage deployments", caseComment: "deployment mutations use project.deployments.manage", grpcRoutes: []string{
			"/assistant_api.AssistantDeploymentService/CreateAssistantApiDeployment",
			"/assistant_api.AssistantDeploymentService/CreateAssistantDebuggerDeployment",
			"/assistant_api.AssistantDeploymentService/CreateAssistantPhoneDeployment",
			"/assistant_api.AssistantDeploymentService/CreateAssistantWebpluginDeployment",
			"/assistant_api.AssistantDeploymentService/CreateAssistantWhatsappDeployment",
			"/assistant_api.AssistantDeploymentService/DisableAssistantApiDeployment",
			"/assistant_api.AssistantDeploymentService/DisableAssistantDebuggerDeployment",
			"/assistant_api.AssistantDeploymentService/DisableAssistantPhoneDeployment",
			"/assistant_api.AssistantDeploymentService/DisableAssistantWebpluginDeployment",
			"/assistant_api.AssistantDeploymentService/DisableAssistantWhatsappDeployment",
		}, want: assistantProjectPolicy("project.deployments.manage")},
		// Case: deployment reads require deployment-read authority.
		{name: "read deployments", caseComment: "deployment reads use project.deployments.read", grpcRoutes: []string{
			"/assistant_api.AssistantDeploymentService/GetAllAssistantApiDeployment",
			"/assistant_api.AssistantDeploymentService/GetAllAssistantDebuggerDeployment",
			"/assistant_api.AssistantDeploymentService/GetAllAssistantPhoneDeployment",
			"/assistant_api.AssistantDeploymentService/GetAllAssistantWebpluginDeployment",
			"/assistant_api.AssistantDeploymentService/GetAllAssistantWhatsappDeployment",
			"/assistant_api.AssistantDeploymentService/GetAssistantApiDeployment",
			"/assistant_api.AssistantDeploymentService/GetAssistantDebuggerDeployment",
			"/assistant_api.AssistantDeploymentService/GetAssistantPhoneDeployment",
			"/assistant_api.AssistantDeploymentService/GetAssistantWebpluginDeployment",
			"/assistant_api.AssistantDeploymentService/GetAssistantWhatsappDeployment",
		}, want: assistantProjectPolicy("project.deployments.read")},
		// Case: resource creation is shared by Assistant, Knowledge, and Document-facing creation routes.
		{name: "create resources", caseComment: "resource creation uses project.resources.create", grpcRoutes: []string{
			"/assistant_api.AssistantService/CreateAssistant",
			"/assistant_api.AssistantService/CreateAssistantConfiguration",
			"/assistant_api.AssistantService/CreateAssistantKnowledge",
			"/assistant_api.AssistantService/CreateAssistantProvider",
			"/assistant_api.AssistantService/CreateAssistantTag",
			"/assistant_api.AssistantService/CreateAssistantTool",
			"/knowledge_api.KnowledgeService/CreateKnowledge",
			"/knowledge_api.KnowledgeService/CreateKnowledgeDocument",
			"/knowledge_api.KnowledgeService/CreateKnowledgeTag",
		}, want: assistantProjectPolicy("project.resources.create")},
		// Case: resource deletion requires delete authority.
		{name: "delete resources", caseComment: "resource deletion uses project.resources.delete", grpcRoutes: []string{
			"/assistant_api.AssistantService/DeleteAssistant",
			"/assistant_api.AssistantService/DeleteAssistantConfiguration",
			"/assistant_api.AssistantService/DeleteAssistantKnowledge",
			"/assistant_api.AssistantService/DeleteAssistantTool",
			"/knowledge_api.KnowledgeService/DeleteKnowledgeDocumentSegment",
		}, want: assistantProjectPolicy("project.resources.delete")},
		// Case: resource queries require read authority.
		{name: "read resources", caseComment: "resource queries use project.resources.read", grpcRoutes: []string{
			"/assistant_api.AssistantService/GetAllAssistant",
			"/assistant_api.AssistantService/GetAllAssistantConfiguration",
			"/assistant_api.AssistantService/GetAllAssistantKnowledge",
			"/assistant_api.AssistantService/GetAllAssistantProvider",
			"/assistant_api.AssistantService/GetAllAssistantTool",
			"/assistant_api.AssistantService/GetAssistant",
			"/assistant_api.AssistantService/GetAssistantConfiguration",
			"/assistant_api.AssistantService/GetAssistantKnowledge",
			"/assistant_api.AssistantService/GetAssistantTool",
			"/knowledge_api.KnowledgeService/GetAllKnowledge",
			"/knowledge_api.KnowledgeService/GetAllKnowledgeDocument",
			"/knowledge_api.KnowledgeService/GetAllKnowledgeDocumentSegment",
			"/knowledge_api.KnowledgeService/GetKnowledge",
		}, want: assistantProjectPolicy("project.resources.read")},
		// Case: conversation and message queries require conversation-read authority.
		{name: "read conversations", caseComment: "conversation queries use project.conversations.read", grpcRoutes: []string{
			"/assistant_api.AssistantService/GetAllAssistantConversation",
			"/assistant_api.AssistantService/GetAllAssistantMessage",
			"/assistant_api.AssistantService/GetAllConversationMessage",
			"/assistant_api.AssistantService/GetAllMessage",
			"/assistant_api.AssistantService/GetAssistantConversation",
			"/talk_api.TalkService/GetAllAssistantConversation",
			"/talk_api.TalkService/GetAllConversationMessage",
		}, want: assistantProjectPolicy("project.conversations.read")},
		// Case: dashboards, logs, and telemetry require observability-read authority.
		{name: "read observability", caseComment: "observability queries use project.observability.read", grpcRoutes: []string{
			"/assistant_api.AssistantService/GetAllAssistantHTTPLog",
			"/assistant_api.AssistantService/GetAllAssistantToolLog",
			"/assistant_api.AssistantService/GetAssistantDashboard",
			"/assistant_api.AssistantService/GetAssistantHTTPLog",
			"/assistant_api.AssistantService/GetAssistantToolLog",
			"/dashboard_api.ProjectDashboardAnalyticsService/GetProjectDashboardAnalytics",
			"/knowledge_api.KnowledgeService/GetAllKnowledgeLog",
			"/knowledge_api.KnowledgeService/GetKnowledgeLog",
			"/observability_api.ObservabilityService/GetAllTelemetry",
		}, want: assistantProjectPolicy("project.observability.read")},
		// Case: retrying an HTTP log reads observability state and mutates the resource.
		{name: "retry http log", caseComment: "HTTP log retry requires read and update authority", grpcRoutes: []string{
			"/assistant_api.AssistantService/RetryAssistantHTTPLog",
		}, want: assistantProjectPolicy("project.observability.read", "project.resources.update")},
		// Case: Assistant, Knowledge, and Document mutations require resource-update authority.
		{name: "update resources", caseComment: "resource mutations use project.resources.update", grpcRoutes: []string{
			"/assistant_api.AssistantService/UpdateAssistantConfiguration",
			"/assistant_api.AssistantService/UpdateAssistantDetail",
			"/assistant_api.AssistantService/UpdateAssistantKnowledge",
			"/assistant_api.AssistantService/UpdateAssistantTool",
			"/assistant_api.AssistantService/UpdateAssistantVersion",
			"/document_api.DocumentService/IndexKnowledgeDocument",
			"/knowledge_api.KnowledgeService/UpdateKnowledgeDetail",
			"/knowledge_api.KnowledgeService/UpdateKnowledgeDocumentSegment",
		}, want: assistantProjectPolicy("project.resources.update")},
		// Case: live talk execution requires runtime-invoke authority.
		{name: "invoke runtime", caseComment: "live talk execution uses project.runtime.invoke", grpcRoutes: []string{
			"/talk_api.TalkService/AssistantTalk",
			"/talk_api.TalkService/CreateBulkPhoneCall",
			"/talk_api.TalkService/CreateConversationMetric",
			"/talk_api.TalkService/CreateMessageMetric",
			"/talk_api.TalkService/CreatePhoneCall",
			"/talk_api.WebRTC/WebTalk",
		}, want: assistantProjectPolicy("project.runtime.invoke")},
		// Case: deleting a configuration over HTTP requires resource-delete authority.
		{name: "delete configuration http", caseComment: "HTTP configuration deletion uses project.resources.delete", httpRoutes: []string{
			"DELETE /v1/assistant/configurations/:assistantId/:id",
		}, want: assistantProjectPolicy("project.resources.delete")},
		// Case: health probes and established call continuations are public transport routes.
		{name: "public http", caseComment: "health and call continuation routes do not require a Principal", httpRoutes: []string{
			"GET /healthz/",
			"GET /readiness/",
			"GET /v1/talk/calls/:contextId/events",
			"GET /v1/talk/calls/:contextId/media",
			"POST /v1/talk/calls/:contextId/answer",
			"POST /v1/talk/calls/:contextId/events",
		}, want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPublic}},
		// Case: deployment HTTP queries require deployment-read authority.
		{name: "read deployments http", caseComment: "HTTP deployment queries use project.deployments.read", httpRoutes: []string{
			"GET /v1/assistant-deployment/get-all-api-deployment/:assistantId",
			"GET /v1/assistant-deployment/get-all-debugger-deployment/:assistantId",
			"GET /v1/assistant-deployment/get-all-phone-deployment/:assistantId",
			"GET /v1/assistant-deployment/get-all-webplugin-deployment/:assistantId",
			"GET /v1/assistant-deployment/get-all-whatsapp-deployment/:assistantId",
			"GET /v1/assistant-deployment/get-api-deployment/:assistantId",
			"GET /v1/assistant-deployment/get-debugger-deployment/:assistantId",
			"GET /v1/assistant-deployment/get-phone-deployment/:assistantId",
			"GET /v1/assistant-deployment/get-webplugin-deployment/:assistantId",
			"GET /v1/assistant-deployment/get-whatsapp-deployment/:assistantId",
		}, want: assistantProjectPolicy("project.deployments.read")},
		// Case: configuration HTTP queries require resource-read authority.
		{name: "read configurations http", caseComment: "HTTP configuration queries use project.resources.read", httpRoutes: []string{
			"GET /v1/assistant/configurations/:assistantId",
			"GET /v1/assistant/configurations/:assistantId/:id",
		}, want: assistantProjectPolicy("project.resources.read")},
		// Case: telephony ingress and outbound creation require runtime-invoke authority.
		{name: "invoke runtime http", caseComment: "HTTP telephony execution uses project.runtime.invoke", httpRoutes: []string{
			"GET /v1/talk/:telephony/call/:assistantId",
			"GET /v1/talk/:telephony/event/:assistantId",
			"POST /v1/talk/:telephony/call/:assistantId",
			"POST /v1/talk/:telephony/event/:assistantId",
			"POST /v1/talk/create-bulk-phone-call",
			"POST /v1/talk/create-phone-call",
		}, want: assistantProjectPolicy("project.runtime.invoke")},
		// Case: configuration HTTP updates require resource-update authority.
		{name: "update configuration http", caseComment: "HTTP configuration update uses project.resources.update", httpRoutes: []string{
			"PATCH /v1/assistant/configurations/:assistantId/:id",
		}, want: assistantProjectPolicy("project.resources.update")},
		// Case: deployment HTTP mutations require deployment-management authority.
		{name: "manage deployments http", caseComment: "HTTP deployment mutation uses project.deployments.manage", httpRoutes: []string{
			"POST /v1/assistant-deployment/create-api-deployment",
			"POST /v1/assistant-deployment/create-debugger-deployment",
			"POST /v1/assistant-deployment/create-phone-deployment",
			"POST /v1/assistant-deployment/create-webplugin-deployment",
			"POST /v1/assistant-deployment/create-whatsapp-deployment",
		}, want: assistantProjectPolicy("project.deployments.manage")},
		// Case: Assistant and configuration HTTP creation requires resource-create authority.
		{name: "create resources http", caseComment: "HTTP resource creation uses project.resources.create", httpRoutes: []string{
			"POST /v1/assistant/configurations",
			"POST /v1/assistant/create-assistant",
		}, want: assistantProjectPolicy("project.resources.create")},
	}

	seenGRPC := make(map[string]string, len(authorizationPolicy.GRPCRoutes()))
	seenHTTP := make(map[string]string, len(authorizationPolicy.HTTPRoutes()))
	for _, rule := range rules {
		t.Run(rule.name, func(t *testing.T) {
			t.Log(rule.caseComment)
			var allowed []authentication.Principal
			var denied []authentication.Principal
			if rule.want.Authorization == authorizer.AuthorizationAnyOf {
				authorities := append([]authentication.PermissionKey(nil), rule.want.AnyOf[0].Permissions...)
				user, err := authentication.NewDirectPrincipal(
					authentication.Identity{Type: authentication.IdentityUser, ID: 7},
					authentication.Tenant{OrganizationID: 8, ProjectID: 9},
					authentication.Proof{Method: authentication.AuthenticationUserSession, Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "session-7"}},
					authorities,
				)
				if err != nil {
					t.Fatal(err)
				}
				managementProject, err := authentication.NewDirectPrincipal(
					authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9},
					authentication.Tenant{OrganizationID: 8, ProjectID: 9},
					authentication.Proof{Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement, Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "9"}},
					authorities,
				)
				if err != nil {
					t.Fatal(err)
				}
				runtimeProject, err := authentication.NewDelegatedPrincipal(
					authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9},
					authentication.ServiceActor{ID: 1, Issuer: "internal"},
					authentication.Tenant{OrganizationID: 8, ProjectID: 9},
					authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"}},
					authorities,
				)
				if err != nil {
					t.Fatal(err)
				}
				missingPermission, err := authentication.NewDirectPrincipal(
					authentication.Identity{Type: authentication.IdentityUser, ID: 7},
					authentication.Tenant{OrganizationID: 8, ProjectID: 9},
					authentication.Proof{Method: authentication.AuthenticationUserSession, Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "session-7"}},
					nil,
				)
				if err != nil {
					t.Fatal(err)
				}
				wrongCaller, err := authentication.NewDelegatedPrincipal(
					authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9},
					authentication.ServiceActor{ID: 2, Issuer: "external"},
					authentication.Tenant{OrganizationID: 8, ProjectID: 9},
					authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "external-key"}},
					authorities,
				)
				if err != nil {
					t.Fatal(err)
				}
				wrongContext, err := authentication.NewDirectPrincipal(
					authentication.Identity{Type: authentication.IdentityOrganizationCredential, ID: 8},
					authentication.Tenant{OrganizationID: 8},
					authentication.Proof{Method: authentication.AuthenticationOrganizationCredential, Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "8"}},
					nil,
				)
				if err != nil {
					t.Fatal(err)
				}
				allowed = []authentication.Principal{user, managementProject, runtimeProject}
				denied = []authentication.Principal{missingPermission, wrongCaller, wrongContext}
			}

			for _, route := range rule.grpcRoutes {
				if owner, duplicate := seenGRPC[route]; duplicate {
					t.Fatalf("gRPC route %q is already owned by rule %q", route, owner)
				}
				seenGRPC[route] = rule.name
				got, exists := authorizationPolicy.GRPCPolicy(route)
				assertAssistantRoutePolicy(t, route, got, exists, rule.want, allowed, denied)
			}
			for _, route := range rule.httpRoutes {
				if owner, duplicate := seenHTTP[route]; duplicate {
					t.Fatalf("HTTP route %q is already owned by rule %q", route, owner)
				}
				seenHTTP[route] = rule.name
				got, exists := authorizationPolicy.HTTPPolicy(route)
				assertAssistantRoutePolicy(t, route, got, exists, rule.want, allowed, denied)
			}
		})
	}

	if len(seenGRPC) != len(authorizationPolicy.GRPCRoutes()) {
		t.Errorf("tested gRPC routes = %d, policy routes = %d", len(seenGRPC), len(authorizationPolicy.GRPCRoutes()))
	}
	for _, route := range authorizationPolicy.GRPCRoutes() {
		if _, exists := seenGRPC[route]; !exists {
			t.Errorf("gRPC policy route %q has no rule test", route)
		}
	}
	if len(seenHTTP) != len(authorizationPolicy.HTTPRoutes()) {
		t.Errorf("tested HTTP routes = %d, policy routes = %d", len(seenHTTP), len(authorizationPolicy.HTTPRoutes()))
	}
	for _, route := range authorizationPolicy.HTTPRoutes() {
		if _, exists := seenHTTP[route]; !exists {
			t.Errorf("HTTP policy route %q has no rule test", route)
		}
	}
}

func assistantProjectPolicy(permissions ...authentication.PermissionKey) authorizer.RoutePolicy {
	return authorizer.RoutePolicy{
		Authorization: authorizer.AuthorizationAnyOf,
		AnyOf: []authorizer.AlternativePolicy{
			{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: append([]authentication.PermissionKey(nil), permissions...)},
			{
				Actors: []authentication.IdentityType{authentication.IdentityProjectCredential}, Context: authorizer.ContextProject,
				ProjectToken: &authorizer.ProjectTokenPolicy{Audience: authorizer.ProjectTokenAudienceManagement, Binding: authorizer.ProjectTokenBindingProject},
				Permissions:  append([]authentication.PermissionKey(nil), permissions...),
			},
			{
				Actors:         []authentication.IdentityType{authentication.IdentityProjectCredential},
				CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}}, Context: authorizer.ContextProject,
				ProjectToken: &authorizer.ProjectTokenPolicy{Audience: authorizer.ProjectTokenAudienceRuntime, Binding: authorizer.ProjectTokenBindingProject},
				Permissions:  append([]authentication.PermissionKey(nil), permissions...),
			},
		},
	}
}

func assertAssistantRoutePolicy(
	t *testing.T,
	route string,
	got authorizer.RoutePolicy,
	exists bool,
	want authorizer.RoutePolicy,
	allowed []authentication.Principal,
	denied []authentication.Principal,
) {
	t.Helper()
	if !exists || !reflect.DeepEqual(got, want) {
		t.Fatalf("route %q policy = %#v, exists = %v, want %#v", route, got, exists, want)
	}
	authorization := authorizer.RouteAuthorizer{}
	if want.Authorization == authorizer.AuthorizationPublic {
		if err := authorization.Authorize(nil, got); err != nil {
			t.Fatalf("public route %q denied: %v", route, err)
		}
		return
	}
	if want.Authorization == authorizer.AuthorizationDisabled {
		if err := authorization.Authorize(nil, got); err == nil {
			t.Fatalf("disabled route %q allowed", route)
		}
		return
	}
	for index := range allowed {
		if err := authorization.Authorize(&allowed[index], got); err != nil {
			t.Fatalf("route %q denied eligible Principal %d: %v", route, index, err)
		}
	}
	for index := range denied {
		if err := authorization.Authorize(&denied[index], got); err == nil {
			t.Fatalf("route %q allowed ineligible Principal %d", route, index)
		}
	}
	if err := authorization.Authorize(nil, got); err == nil {
		t.Fatalf("route %q allowed without a Principal", route)
	}
}
