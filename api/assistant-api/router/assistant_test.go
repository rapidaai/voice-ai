package assistant_router

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"github.com/gin-gonic/gin"
	assistant_config "github.com/rapidaai/api/assistant-api/config"
	rapida_client "github.com/rapidaai/pkg/clients/rapida"
	"github.com/rapidaai/pkg/commons"

	"os"
)

func TestTalkRoutesAcceptRapidaClient(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}

	for _, name := range []string{"AssistantConversationApiRoute", "TalkApiRoute"} {
		if !functionHasParameter(file, name, "rapidaClient") {
			t.Fatalf("%s does not accept rapidaClient", name)
		}
	}
}

func TestAssistantRouteRegistersProjectDashboardAnalyticsService(t *testing.T) {
	contents, err := os.ReadFile("assistant.go")
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", contents, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if ok && selector.Sel.Name == "RegisterProjectDashboardAnalyticsServiceServer" {
			found = true
		}
		return true
	})
	if !found {
		t.Fatal("ProjectDashboardAnalyticsService is not registered")
	}
}

func TestTalkRoutesUseOnlyProviderNeutralContinuations(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(false))
	if err != nil {
		t.Fatal(err)
	}
	TalkApiRoute(&assistant_config.AssistantConfig{}, engine, logger, nil, nil, nil, nil, &rapida_client.RapidaClient{})
	routes := make(map[string]struct{})
	for _, route := range engine.Routes() {
		routes[route.Method+" "+route.Path] = struct{}{}
	}

	for _, route := range []string{
		"GET /v1/talk/calls/:contextId/media",
		"GET /v1/talk/calls/:contextId/events",
		"POST /v1/talk/calls/:contextId/events",
		"POST /v1/talk/calls/:contextId/answer",
	} {
		// Contract: every continuation route is provider-neutral and context-bound.
		if _, exists := routes[route]; !exists {
			t.Errorf("continuation route %q is not registered", route)
		}
	}
	for _, route := range []string{
		"GET /v1/talk/:telephony/ctx/:contextId",
		"GET /v1/talk/:telephony/ctx/:contextId/event",
		"POST /v1/talk/:telephony/ctx/:contextId/event",
	} {
		// Contract: legacy provider-specific continuation routes are absent.
		if _, exists := routes[route]; exists {
			t.Errorf("legacy continuation route %q remains registered", route)
		}
	}
}

func functionHasParameter(file *ast.File, functionName, parameterName string) bool {
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Name.Name != functionName {
			continue
		}
		for _, field := range function.Type.Params.List {
			for _, name := range field.Names {
				if name.Name == parameterName {
					return true
				}
			}
		}
	}
	return false
}
