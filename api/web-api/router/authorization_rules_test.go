// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package web_router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	web_config "github.com/rapidaai/api/web-api/config"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/rapidaai/config"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/authentication/authorizer"
	"github.com/rapidaai/pkg/authentication/policy"
	"github.com/rapidaai/pkg/authentication/resolver"
	"github.com/rapidaai/pkg/clients"
	"github.com/rapidaai/pkg/commons"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	"github.com/rapidaai/pkg/types"
)

func TestBillingWebhookRoutesAllProvidersToControllerValidation(t *testing.T) {
	servicePolicy, err := policy.NewWebAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	for _, selected := range []string{"", "stripe", "razorpay"} {
		t.Run(selected, func(t *testing.T) {
			cfg := &web_config.WebAppConfig{BillingConfig: &web_config.BillingConfig{Provider: selected}}
			engine := gin.New()
			engine.Use(middleware_authentication.NewPolicyHTTPMiddleware(servicePolicy, logger))
			WebApiRoute(cfg, make([]byte, 32), engine, grpc.NewServer(), logger, nil, nil)
			hasWebhook := false
			for _, route := range engine.Routes() {
				if route.Method == http.MethodPost && route.Path == "/v1/billing/:provider/webhook/" {
					hasWebhook = true
					break
				}
			}
			if !hasWebhook {
				t.Fatal("provider callback registration depends on deployment configuration")
			}
			for _, requested := range []string{"stripe", "razorpay", "unknown"} {
				response := httptest.NewRecorder()
				engine.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/v1/billing/"+requested+"/webhook/", nil))
				want := http.StatusBadRequest
				if selected == "stripe" && requested == "stripe" {
					want = http.StatusServiceUnavailable
				}
				if response.Code != want {
					t.Fatalf("configured=%q requested=%q status=%d want=%d", selected, requested, response.Code, want)
				}
			}
		})
	}
}

type webAuthorizationRule struct {
	name      string
	comment   string
	transport string
	routes    []string
	want      authorizer.RoutePolicy
}

func TestWebAuthorizationPolicyRules(t *testing.T) {
	servicePolicy, err := policy.NewWebAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}

	rules := []webAuthorizationRule{
		webProjectPermissionRule("deployment management", "Deployment mutations require Project deployment-management authority.", "project.deployments.manage",
			"/assistant_api.AssistantDeploymentService/CreateAssistantApiDeployment",
			"/assistant_api.AssistantDeploymentService/CreateAssistantDebuggerDeployment",
			"/assistant_api.AssistantDeploymentService/CreateAssistantPhoneDeployment",
			"/assistant_api.AssistantDeploymentService/CreateAssistantWebpluginDeployment",
			"/assistant_api.AssistantDeploymentService/CreateAssistantWhatsappDeployment",
			"/assistant_api.AssistantDeploymentService/DisableAssistantApiDeployment",
			"/assistant_api.AssistantDeploymentService/DisableAssistantDebuggerDeployment",
			"/assistant_api.AssistantDeploymentService/DisableAssistantPhoneDeployment",
			"/assistant_api.AssistantDeploymentService/DisableAssistantWebpluginDeployment",
			"/assistant_api.AssistantDeploymentService/DisableAssistantWhatsappDeployment"),
		webProjectPermissionRule("deployment read", "Deployment reads require Project deployment-read authority.", "project.deployments.read",
			"/assistant_api.AssistantDeploymentService/GetAllAssistantApiDeployment",
			"/assistant_api.AssistantDeploymentService/GetAllAssistantDebuggerDeployment",
			"/assistant_api.AssistantDeploymentService/GetAllAssistantPhoneDeployment",
			"/assistant_api.AssistantDeploymentService/GetAllAssistantWebpluginDeployment",
			"/assistant_api.AssistantDeploymentService/GetAllAssistantWhatsappDeployment",
			"/assistant_api.AssistantDeploymentService/GetAssistantApiDeployment",
			"/assistant_api.AssistantDeploymentService/GetAssistantDebuggerDeployment",
			"/assistant_api.AssistantDeploymentService/GetAssistantPhoneDeployment",
			"/assistant_api.AssistantDeploymentService/GetAssistantWebpluginDeployment",
			"/assistant_api.AssistantDeploymentService/GetAssistantWhatsappDeployment"),
		webProjectPermissionRule("resource create", "Project resource creation requires resource-create authority.", "project.resources.create",
			"/assistant_api.AssistantService/CreateAssistant",
			"/assistant_api.AssistantService/CreateAssistantConfiguration",
			"/assistant_api.AssistantService/CreateAssistantKnowledge",
			"/assistant_api.AssistantService/CreateAssistantProvider",
			"/assistant_api.AssistantService/CreateAssistantTag",
			"/assistant_api.AssistantService/CreateAssistantTool",
			"/endpoint_api.EndpointService/CreateEndpoint",
			"/endpoint_api.EndpointService/ForkEndpoint",
			"/knowledge_api.KnowledgeService/CreateKnowledge",
			"/knowledge_api.KnowledgeService/CreateKnowledgeDocument",
			"/knowledge_api.KnowledgeService/CreateKnowledgeTag"),
		webProjectPermissionRule("resource delete", "Project resource deletion requires resource-delete authority.", "project.resources.delete",
			"/assistant_api.AssistantService/DeleteAssistant",
			"/assistant_api.AssistantService/DeleteAssistantConfiguration",
			"/assistant_api.AssistantService/DeleteAssistantKnowledge",
			"/assistant_api.AssistantService/DeleteAssistantTool",
			"/knowledge_api.KnowledgeService/DeleteKnowledgeDocumentSegment"),
		webProjectPermissionRule("resource read", "Project resource reads require resource-read authority.", "project.resources.read",
			"/assistant_api.AssistantService/GetAllAssistant",
			"/assistant_api.AssistantService/GetAllAssistantConfiguration",
			"/assistant_api.AssistantService/GetAllAssistantKnowledge",
			"/assistant_api.AssistantService/GetAllAssistantProvider",
			"/assistant_api.AssistantService/GetAllAssistantTool",
			"/assistant_api.AssistantService/GetAssistant",
			"/assistant_api.AssistantService/GetAssistantConfiguration",
			"/assistant_api.AssistantService/GetAssistantKnowledge",
			"/assistant_api.AssistantService/GetAssistantTool",
			"/endpoint_api.EndpointService/GetAllEndpoint",
			"/endpoint_api.EndpointService/GetAllEndpointProviderModel",
			"/endpoint_api.EndpointService/GetEndpoint",
			"/knowledge_api.KnowledgeService/GetAllKnowledge",
			"/knowledge_api.KnowledgeService/GetAllKnowledgeDocument",
			"/knowledge_api.KnowledgeService/GetAllKnowledgeDocumentSegment",
			"/knowledge_api.KnowledgeService/GetKnowledge"),
		webProjectPermissionRule("conversation read", "Conversation data requires conversation-read authority.", "project.conversations.read",
			"/assistant_api.AssistantService/GetAllAssistantConversation",
			"/assistant_api.AssistantService/GetAllAssistantMessage",
			"/assistant_api.AssistantService/GetAllConversationMessage",
			"/assistant_api.AssistantService/GetAllMessage",
			"/assistant_api.AssistantService/GetAssistantConversation"),
		webProjectPermissionRule("observability read", "Project logs, telemetry, and dashboards require observability-read authority.", "project.observability.read",
			"/assistant_api.AssistantService/GetAllAssistantHTTPLog",
			"/assistant_api.AssistantService/GetAllAssistantToolLog",
			"/assistant_api.AssistantService/GetAssistantDashboard",
			"/assistant_api.AssistantService/GetAssistantHTTPLog",
			"/assistant_api.AssistantService/GetAssistantToolLog",
			"/billing_api.ProductUsageService/GetProductUsages",
			"/dashboard_api.DashboardService/GetProjectDashboard",
			"/endpoint_api.EndpointService/GetAllEndpointLog",
			"/endpoint_api.EndpointService/GetEndpointLog",
			"/knowledge_api.KnowledgeService/GetAllKnowledgeLog",
			"/knowledge_api.KnowledgeService/GetKnowledgeLog",
			"/observability_api.ObservabilityService/GetAllTelemetry"),
		webProjectPermissionsRule("retry observable request", "Retrying an observed request requires both observability-read and resource-update authority.",
			[]authentication.PermissionKey{"project.observability.read", "project.resources.update"},
			"/assistant_api.AssistantService/RetryAssistantHTTPLog"),
		webProjectPermissionRule("resource update", "Project resource changes require resource-update authority.", "project.resources.update",
			"/assistant_api.AssistantService/UpdateAssistantConfiguration",
			"/assistant_api.AssistantService/UpdateAssistantDetail",
			"/assistant_api.AssistantService/UpdateAssistantKnowledge",
			"/assistant_api.AssistantService/UpdateAssistantTool",
			"/assistant_api.AssistantService/UpdateAssistantVersion",
			"/document_api.DocumentService/IndexKnowledgeDocument",
			"/endpoint_api.EndpointService/CreateEndpointCacheConfiguration",
			"/endpoint_api.EndpointService/CreateEndpointProviderModel",
			"/endpoint_api.EndpointService/CreateEndpointRetryConfiguration",
			"/endpoint_api.EndpointService/CreateEndpointTag",
			"/endpoint_api.EndpointService/UpdateEndpointDetail",
			"/endpoint_api.EndpointService/UpdateEndpointVersion",
			"/knowledge_api.KnowledgeService/UpdateKnowledgeDetail",
			"/knowledge_api.KnowledgeService/UpdateKnowledgeDocumentSegment"),
		{
			name: "internal product usage creation", comment: "Product usage writes accept only authenticated Project-bound subjects called by the internal service.", transport: "grpc",
			routes: []string{"/billing_api.ProductUsageService/CreateProductUsage"},
			want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated,
				Actors:         []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential, authentication.IdentityService},
				CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}}, Context: authorizer.ContextProject,
				ProjectToken: &authorizer.ProjectTokenPolicy{Audience: authorizer.ProjectTokenAudienceRuntime, Binding: authorizer.ProjectTokenBindingProject}},
		},
		webOrganizationPermissionRule("organization billing read", "Billing reads require selected organization billing-read authority.", "organization.billing.read",
			"/billing_api.BillingService/GetAllPlans",
			"/billing_api.BillingService/GetAllAddons",
			"/billing_api.BillingService/GetSubscription",
			"/billing_api.BillingService/GetBillingOverview",
			"/billing_api.BillingService/ListInvoices"),
		webOrganizationPermissionRule("organization billing manage", "Hosted billing actions require selected organization billing-management authority.", "organization.billing.manage",
			"/billing_api.BillingService/CreateCheckoutSession",
			"/billing_api.BillingService/CreateBillingManagementSession"),
		webOrganizationPermissionRule("organization usage read", "Organization usage reads require billing-read authority.", "organization.billing.read",
			"/billing_api.ProductUsageService/GetOrganizationUsages",
			"/billing_api.ProductUsageService/GetOrganizationUsageSummary"),
		webDisabledRule("disabled gRPC operations", "Unimplemented or intentionally unavailable gRPC operations fail closed.",
			"/connect_api.ConnectService/GeneralConnect",
			"/endpoint_api.Deployment/Probe",
			"/endpoint_api.Deployment/Update",
			"/integration_api.AuditLoggingService/CreateMetadata",
			"/vault_api.VaultService/DeleteCredential",
			"/vault_api.VaultService/GetOauth2Credential"),
		webProjectPermissionRule("connector credential use", "Connector files require provider-credential-use authority.", "project.provider_credentials.use",
			"/connect_api.ConnectService/GetConnectorFiles"),
		webRuntimeProjectPermissionRule("endpoint runtime invoke", "Endpoint invocation accepts runtime-scoped User or Project subjects with runtime-invoke authority.", "project.runtime.invoke",
			"/endpoint_api.Deployment/Invoke"),
		webProjectPermissionRule("audit read", "Integration audit reads require audit-read authority.", "project.audit.read",
			"/integration_api.AuditLoggingService/GetAllAuditLog",
			"/integration_api.AuditLoggingService/GetAuditLog"),
		{
			name: "user self service", comment: "User profile and notification operations require an authenticated User without tenant permissions.", transport: "grpc",
			routes: []string{
				"/notification_api.NotificationService/GetNotificationSettting",
				"/notification_api.NotificationService/UpdateNotificationSetting",
				"/web_api.AuthenticationService/Authorize",
				"/web_api.AuthenticationService/ChangePassword",
				"/web_api.AuthenticationService/GetUser",
				"/web_api.AuthenticationService/UpdateUser",
				"/web_api.OrganizationService/CreateOrganization",
				"/web_api.OrganizationService/ListOrganizations",
			},
			want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated,
				Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextUser},
		},
		{
			name: "provider credential create", comment: "Provider credential creation accepts either Organization or Project creation authority on an exact Project.", transport: "grpc",
			routes: []string{"/vault_api.VaultService/CreateProviderCredential"},
			want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{
				{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"organization.provider_credentials.create"}},
				{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"project.provider_credentials.create"}},
			}},
		},
		{
			name: "provider credential metadata read", comment: "Credential metadata reads accept Organization authority or Project authority with management proof.", transport: "grpc",
			routes: []string{"/vault_api.VaultService/GetAllOrganizationCredential"},
			want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{
				{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"organization.provider_credentials.read_metadata"}},
				{Actors: []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential}, Context: authorizer.ContextProject,
					ProjectToken: &authorizer.ProjectTokenPolicy{Audience: authorizer.ProjectTokenAudienceManagement, Binding: authorizer.ProjectTokenBindingProject}, Permissions: []authentication.PermissionKey{"project.provider_credentials.read_metadata"}},
			}},
		},
		{
			name: "provider credential plaintext use", comment: "Plaintext credential access accepts trusted internal callers or explicitly privileged management subjects.", transport: "grpc",
			routes: []string{"/vault_api.VaultService/GetCredential"},
			want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{
				{Actors: []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential, authentication.IdentityService},
					CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}}, Context: authorizer.ContextProject,
					ProjectToken: &authorizer.ProjectTokenPolicy{Audience: authorizer.ProjectTokenAudienceRuntime, Binding: authorizer.ProjectTokenBindingProject}, Authenticated: true},
				{Actors: []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential}, Context: authorizer.ContextProject,
					ProjectToken: &authorizer.ProjectTokenPolicy{Audience: authorizer.ProjectTokenAudienceManagement, Binding: authorizer.ProjectTokenBindingProject}, Permissions: []authentication.PermissionKey{"project.provider_credentials.use"}},
			}},
		},
	}

	rules = append(rules, webAdministrationAuthorizationRules()...)
	assertWebAuthorizationRules(t, servicePolicy, rules)
}

func TestWebVaultPolicyAcceptsSignedRuntimePrincipals(t *testing.T) {
	servicePolicy, err := policy.NewWebAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	routePolicy, exists := servicePolicy.GRPCPolicy("/vault_api.VaultService/GetCredential")
	if !exists {
		t.Fatal("Vault credential policy is missing")
	}
	tenant := authentication.Tenant{OrganizationID: 8, ProjectID: 9}
	permissions := []authentication.PermissionKey{"project.runtime.invoke"}
	projectToken := &authorizer.ProjectTokenPolicy{
		Audience: authorizer.ProjectTokenAudienceRuntime,
		Binding:  authorizer.ProjectTokenBindingProject,
	}
	tests := []struct {
		name        string
		caseComment string
		principal   authentication.Principal
	}{
		{
			name:        "debugger user",
			caseComment: "Case: a debugger User keeps its tenant and runtime authority through the signed internal assertion.",
			principal:   webRulePrincipal(t, authentication.IdentityUser, authorizer.ContextProject, nil, nil, permissions),
		},
		{
			name:        "widget project",
			caseComment: "Case: a widget Project keeps its tenant and runtime authority through the signed internal assertion.",
			principal:   webRulePrincipal(t, authentication.IdentityProjectCredential, authorizer.ContextProject, projectToken, nil, permissions),
		},
	}
	appConfig := &config.AppConfig{Secret: "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="}
	client := clients.NewInternalClient(appConfig, "web-api", nil, nil)
	principalResolver := resolver.NewServicePrincipalResolver("web-api", appConfig.ServiceAuthenticationKey())
	authorization := authorizer.RouteAuthorizer{}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.caseComment)
			authContext, err := client.WithAuth(context.Background(), test.principal)
			if err != nil {
				t.Fatal(err)
			}
			outgoingMetadata, ok := metadata.FromOutgoingContext(authContext)
			assertions := outgoingMetadata.Get(types.SERVICE_SCOPE_KEY)
			if !ok || len(assertions) != 1 {
				t.Fatalf("service assertion metadata = %v", outgoingMetadata)
			}
			delegated, err := principalResolver.Resolve(
				context.Background(), resolver.ServiceAssertionCredential{Assertion: assertions[0]},
			)
			if err != nil {
				t.Fatal(err)
			}
			if delegated.Subject() != test.principal.Subject() || delegated.Tenant() != tenant ||
				!reflect.DeepEqual(delegated.Authorities(), permissions) {
				t.Fatalf("delegated Principal = subject %+v tenant %+v authorities %v",
					delegated.Subject(), delegated.Tenant(), delegated.Authorities())
			}
			if actor, delegatedByService := delegated.Actor(); !delegatedByService ||
				actor != (authentication.ServiceActor{ID: 1, Issuer: "internal"}) {
				t.Fatalf("delegated actor = %+v, %v", actor, delegatedByService)
			}
			if err := authorization.Authorize(&delegated, routePolicy); err != nil {
				t.Fatalf("signed runtime Principal denied: %v", err)
			}
		})
	}
}

func webAdministrationAuthorizationRules() []webAuthorizationRule {
	return []webAuthorizationRule{
		webOrganizationPermissionRule("archive custom role", "Archiving a custom role requires Organization role-archive authority.", "organization.roles.archive",
			"/web_api.AccessManagementService/ArchiveCustomRole"),
		webOrganizationPermissionRule("create custom role", "Creating a custom role requires Organization role-create authority.", "organization.roles.create",
			"/web_api.AccessManagementService/CreateCustomRole"),
		{
			name: "read role catalog", comment: "Role catalog reads accept either Organization or Project role-read authority.", transport: "grpc",
			routes: []string{
				"/web_api.AccessManagementService/GetRole",
				"/web_api.AccessManagementService/ListPermissions",
				"/web_api.AccessManagementService/ListRoles",
			},
			want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{
				{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextOrganization, Permissions: []authentication.PermissionKey{"organization.roles.read"}},
				{Actors: []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential}, Context: authorizer.ContextProject,
					ProjectToken: &authorizer.ProjectTokenPolicy{Audience: authorizer.ProjectTokenAudienceManagement, Binding: authorizer.ProjectTokenBindingProject}, Permissions: []authentication.PermissionKey{"project.roles.read"}},
			}},
		},
		webOrganizationPermissionRule("update custom role", "Custom role permission and metadata changes require Organization role-update authority.", "organization.roles.update",
			"/web_api.AccessManagementService/ReduceCustomRolePermissions",
			"/web_api.AccessManagementService/UpdateCustomRole"),
		webPublicRule("public authentication", "Credential bootstrap operations are intentionally public and authenticate inside their handlers.", "grpc",
			"/web_api.AuthenticationService/Authenticate",
			"/web_api.AuthenticationService/CreatePassword",
			"/web_api.AuthenticationService/ForgotPassword",
			"/web_api.AuthenticationService/Github",
			"/web_api.AuthenticationService/Google",
			"/web_api.AuthenticationService/Linkedin",
			"/web_api.AuthenticationService/RegisterUser"),
		webOrganizationPermissionRule("list organization members", "Organization member listing requires member-read authority.", "organization.members.read",
			"/web_api.AuthenticationService/GetAllUser"),
		{
			name: "verify internal credential", comment: "Credential verification is restricted to the direct internal Service identity.", transport: "grpc",
			routes: []string{"/web_api.AuthenticationService/VerifyToken"},
			want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated,
				Actors:         []authentication.IdentityType{authentication.IdentityService},
				CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}}, Context: authorizer.ContextService},
		},
		webOrganizationPermissionRule("remove organization member", "Removing an Organization member requires member-remove authority.", "organization.members.remove",
			"/web_api.OrganizationService/DeleteUserFromOrganization"),
		webOrganizationPermissionRule("read organization", "Reading Organization details requires organization-read authority.", "organization.read",
			"/web_api.OrganizationService/GetOrganization"),
		webOrganizationPermissionsRule("invite organization member", "Inviting a member requires both invitation and Organization-access authority.",
			[]authentication.PermissionKey{"organization.members.invite", "organization.access.manage"},
			"/web_api.OrganizationService/InviteUserToOrganization"),
		webOrganizationPermissionRule("read organization audit", "Organization audit history requires audit-read authority.", "organization.audit.read",
			"/web_api.OrganizationService/ListOrganizationAuditEvents"),
		webOrganizationPermissionRule("update organization", "Organization metadata changes require organization-update authority.", "organization.update",
			"/web_api.OrganizationService/UpdateOrganization"),
		webOrganizationPermissionRule("manage organization access", "Organization and Project role assignments require Organization access-management authority.", "organization.access.manage",
			"/web_api.OrganizationService/UpdateUserOrganizationRole",
			"/web_api.ProjectService/AddUserToProjects"),
		webUserProjectPermissionRule("archive project", "Project archival requires a User with project-archive authority.", "project.archive",
			"/web_api.ProjectService/ArchiveProject"),
		webOrganizationPermissionRule("create project", "Project creation requires Organization project-create authority.", "organization.projects.create",
			"/web_api.ProjectService/CreateProject"),
		{
			name: "manage project credentials", comment: "Project credential creation and listing accept Organization or Project access-management authority.", transport: "grpc",
			routes: []string{
				"/web_api.ProjectService/CreateProjectCredential",
				"/web_api.ProjectService/GetAllProjectCredential",
			},
			want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{
				{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"organization.access.manage"}},
				{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"project.access.manage"}},
			}},
		},
		webUserProjectPermissionRule("remove project member", "Removing a Project member requires Project access-management authority.", "project.access.manage",
			"/web_api.ProjectService/DeleteUserFromProject"),
		webOrganizationPermissionRule("list projects", "Organization Project listing requires Organization project-read authority.", "organization.projects.read",
			"/web_api.ProjectService/GetAllProject"),
		webProjectPermissionRule("read project", "Project details require project-read authority from a User or management Project credential.", "project.read",
			"/web_api.ProjectService/GetProject"),
		{
			name: "revoke project credential", comment: "Project credential revocation accepts Organization or Project token-revoke authority.", transport: "grpc",
			routes: []string{"/web_api.ProjectService/RevokeProjectCredential"},
			want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{
				{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"organization.project_access_tokens.revoke"}},
				{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"project.access_tokens.revoke"}},
			}},
		},
		webUserProjectPermissionRule("update project", "Project metadata changes require a User with project-update authority.", "project.update",
			"/web_api.ProjectService/UpdateProject"),
		webPublicRule("public HTTP routes", "Health, readiness, OAuth callbacks, and authentication bootstrap HTTP routes are public.", "http",
			"GET /healthz/",
			"GET /oauth/github/",
			"GET /oauth/google/",
			"GET /oauth/linkedin/",
			"GET /readiness/",
			"POST /v1/auth/authenticate/",
			"POST /v1/auth/register-user/"),
		webPublicRule("billing webhook", "Provider signatures are verified by the billing webhook controller.", "http",
			"POST /v1/billing/:provider/webhook/"),
		webDisabledHTTPRule("disabled connector callbacks", "Connector callback routes remain unavailable until their authorization contract is implemented.",
			"GET /v1/connect-action/gmail/",
			"GET /v1/connect-action/jira/",
			"GET /v1/connect-action/slack/",
			"GET /v1/connect-crm/hubspot/",
			"GET /v1/connect-knowledge/confluence/",
			"GET /v1/connect-knowledge/github/",
			"GET /v1/connect-knowledge/gitlab/",
			"GET /v1/connect-knowledge/google-drive/",
			"GET /v1/connect-knowledge/microsoft-onedrive/",
			"GET /v1/connect-knowledge/notion/",
			"GET /v1/connect-knowledge/sharepoint/"),
	}
}

func webProjectPermissionRule(name, comment string, permission authentication.PermissionKey, routes ...string) webAuthorizationRule {
	return webProjectPermissionsRule(name, comment, []authentication.PermissionKey{permission}, routes...)
}

func webProjectPermissionsRule(name, comment string, permissions []authentication.PermissionKey, routes ...string) webAuthorizationRule {
	return webAuthorizationRule{
		name: name, comment: comment, transport: "grpc", routes: routes,
		want: authorizer.RoutePolicy{
			Authorization: authorizer.AuthorizationPermission,
			Actors:        []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential},
			Context:       authorizer.ContextProject,
			ProjectToken: &authorizer.ProjectTokenPolicy{
				Audience: authorizer.ProjectTokenAudienceManagement,
				Binding:  authorizer.ProjectTokenBindingProject,
			},
			Permissions: permissions,
		},
	}
}

func webRuntimeProjectPermissionRule(name, comment string, permission authentication.PermissionKey, routes ...string) webAuthorizationRule {
	rule := webProjectPermissionRule(name, comment, permission, routes...)
	rule.want.ProjectToken.Audience = authorizer.ProjectTokenAudienceRuntime
	return rule
}

func webUserProjectPermissionRule(name, comment string, permission authentication.PermissionKey, routes ...string) webAuthorizationRule {
	return webAuthorizationRule{
		name: name, comment: comment, transport: "grpc", routes: routes,
		want: authorizer.RoutePolicy{
			Authorization: authorizer.AuthorizationPermission,
			Actors:        []authentication.IdentityType{authentication.IdentityUser},
			Context:       authorizer.ContextProject,
			Permissions:   []authentication.PermissionKey{permission},
		},
	}
}

func webOrganizationPermissionRule(name, comment string, permission authentication.PermissionKey, routes ...string) webAuthorizationRule {
	return webOrganizationPermissionsRule(name, comment, []authentication.PermissionKey{permission}, routes...)
}

func webOrganizationPermissionsRule(name, comment string, permissions []authentication.PermissionKey, routes ...string) webAuthorizationRule {
	return webAuthorizationRule{
		name: name, comment: comment, transport: "grpc", routes: routes,
		want: authorizer.RoutePolicy{
			Authorization: authorizer.AuthorizationPermission,
			Actors:        []authentication.IdentityType{authentication.IdentityUser},
			Context:       authorizer.ContextOrganization,
			Permissions:   permissions,
		},
	}
}

func webPublicRule(name, comment, transport string, routes ...string) webAuthorizationRule {
	return webAuthorizationRule{
		name: name, comment: comment, transport: transport, routes: routes,
		want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPublic},
	}
}

func webDisabledRule(name, comment string, routes ...string) webAuthorizationRule {
	return webAuthorizationRule{
		name: name, comment: comment, transport: "grpc", routes: routes,
		want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationDisabled},
	}
}

func webDisabledHTTPRule(name, comment string, routes ...string) webAuthorizationRule {
	rule := webDisabledRule(name, comment, routes...)
	rule.transport = "http"
	return rule
}

func assertWebAuthorizationRules(t *testing.T, servicePolicy *policy.ServicePolicy, rules []webAuthorizationRule) {
	t.Helper()
	testedGRPC := make(map[string]struct{}, len(servicePolicy.GRPCRoutes()))
	testedHTTP := make(map[string]struct{}, len(servicePolicy.HTTPRoutes()))
	for _, rule := range rules {
		rule := rule
		t.Run(rule.name, func(t *testing.T) {
			t.Log("Case: " + rule.comment)
			if rule.comment == "" || len(rule.routes) == 0 || rule.want.Validate() != nil {
				t.Fatalf("invalid rule test contract: %#v", rule)
			}
			for _, route := range rule.routes {
				route := route
				t.Run(route, func(t *testing.T) {
					var got authorizer.RoutePolicy
					var exists bool
					switch rule.transport {
					case "grpc":
						if _, duplicate := testedGRPC[route]; duplicate {
							t.Fatalf("gRPC route %q appears in more than one rule", route)
						}
						testedGRPC[route] = struct{}{}
						got, exists = servicePolicy.GRPCPolicy(route)
					case "http":
						if _, duplicate := testedHTTP[route]; duplicate {
							t.Fatalf("HTTP route %q appears in more than one rule", route)
						}
						testedHTTP[route] = struct{}{}
						got, exists = servicePolicy.HTTPPolicy(route)
					default:
						t.Fatalf("unknown transport %q", rule.transport)
					}
					if !exists || !reflect.DeepEqual(got, rule.want) {
						t.Fatalf("policy = %#v, exists = %v, want %#v", got, exists, rule.want)
					}
				})
			}
			assertWebAuthorizationOutcome(t, rule.want)
		})
	}
	assertWebRuleInventory(t, "gRPC", servicePolicy.GRPCRoutes(), testedGRPC)
	assertWebRuleInventory(t, "HTTP", servicePolicy.HTTPRoutes(), testedHTTP)
}

func assertWebRuleInventory(t *testing.T, transport string, policyRoutes []string, tested map[string]struct{}) {
	t.Helper()
	if len(policyRoutes) != len(tested) {
		t.Errorf("%s policy routes = %d, rule-tested routes = %d", transport, len(policyRoutes), len(tested))
	}
	for _, route := range policyRoutes {
		if _, exists := tested[route]; !exists {
			t.Errorf("%s policy route %q has no rule test", transport, route)
		}
	}
}

func assertWebAuthorizationOutcome(t *testing.T, routePolicy authorizer.RoutePolicy) {
	t.Helper()
	authorization := authorizer.RouteAuthorizer{}
	switch routePolicy.Authorization {
	case authorizer.AuthorizationPublic:
		if err := authorization.Authorize(nil, routePolicy); err != nil {
			t.Fatalf("public rule denied an anonymous request: %v", err)
		}
		return
	case authorizer.AuthorizationDisabled:
		if err := authorization.Authorize(nil, routePolicy); err == nil {
			t.Fatal("disabled rule allowed an anonymous request")
		}
		return
	case authorizer.AuthorizationAnyOf:
		for index, alternative := range routePolicy.AnyOf {
			for _, actor := range alternative.Actors {
				principal := webRulePrincipal(t, actor, alternative.Context, alternative.ProjectToken,
					alternative.CallerServices, alternative.Permissions)
				if err := authorization.Authorize(&principal, routePolicy); err != nil {
					t.Errorf("alternative %d actor %s was denied: %v", index, actor, err)
				}
			}
		}
	default:
		for _, actor := range routePolicy.Actors {
			principal := webRulePrincipal(t, actor, routePolicy.Context, routePolicy.ProjectToken,
				routePolicy.CallerServices, routePolicy.Permissions)
			if err := authorization.Authorize(&principal, routePolicy); err != nil {
				t.Errorf("actor %s was denied: %v", actor, err)
			}
		}
	}
	if err := authorization.Authorize(nil, routePolicy); err == nil {
		t.Fatal("protected rule allowed a missing Principal")
	}
	if routePolicy.Authorization == authorizer.AuthorizationPermission || routePolicy.Authorization == authorizer.AuthorizationAnyOf {
		unprivileged := webRulePrincipal(t, authentication.IdentityUser, authorizer.ContextProject, nil, nil, nil)
		if err := authorization.Authorize(&unprivileged, routePolicy); err == nil {
			t.Fatal("protected rule allowed an unprivileged User")
		}
	}
}

func webRulePrincipal(t *testing.T, actor authentication.IdentityType, context authorizer.Context,
	projectToken *authorizer.ProjectTokenPolicy, callers []authorizer.CallerServicePolicy,
	permissions []authentication.PermissionKey,
) authentication.Principal {
	t.Helper()
	tenant := authentication.Tenant{}
	switch context {
	case authorizer.ContextOrganization:
		tenant.OrganizationID = 8
	case authorizer.ContextProject:
		tenant = authentication.Tenant{OrganizationID: 8, ProjectID: 9}
	}
	serviceProof := authentication.Proof{
		Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal,
		Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "test-signing-key"},
	}
	var principal authentication.Principal
	var err error
	switch actor {
	case authentication.IdentityUser:
		if len(callers) > 0 {
			principal, err = authentication.NewDelegatedPrincipal(
				authentication.Identity{Type: authentication.IdentityUser, ID: 7},
				authentication.ServiceActor{ID: callers[0].ActorID, Issuer: callers[0].Issuer}, tenant, serviceProof, permissions,
			)
		} else {
			principal, err = authentication.NewDirectPrincipal(
				authentication.Identity{Type: authentication.IdentityUser, ID: 7}, tenant,
				authentication.Proof{Method: authentication.AuthenticationUserSession,
					Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "test-session"}}, permissions,
			)
		}
	case authentication.IdentityProjectCredential:
		if len(callers) > 0 && projectToken != nil && projectToken.Audience == authorizer.ProjectTokenAudienceRuntime {
			principal, err = authentication.NewDelegatedPrincipal(
				authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9},
				authentication.ServiceActor{ID: callers[0].ActorID, Issuer: callers[0].Issuer}, tenant, serviceProof, permissions,
			)
		} else {
			principal, err = authentication.NewDirectPrincipal(
				authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9}, tenant,
				authentication.Proof{Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement,
					Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "9"}}, permissions,
			)
		}
	case authentication.IdentityService:
		principal, err = authentication.NewDirectPrincipal(
			authentication.Identity{Type: authentication.IdentityService, ID: 1, Issuer: "internal"}, tenant, serviceProof, nil,
		)
	default:
		t.Fatalf("unsupported actor %q", actor)
	}
	if err != nil {
		t.Fatalf("construct %s Principal: %v", actor, err)
	}
	return principal
}
