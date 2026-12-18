// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	rapida_client "github.com/rapidaai/pkg/clients/rapida"
)

func TestAppRunnerRetainsRapidaClient(t *testing.T) {
	t.Parallel()

	clients := &rapida_client.RapidaClient{}
	app := AppRunner{Clients: clients}

	if app.Clients != clients {
		t.Fatal("AppRunner did not retain the Rapida client")
	}
}

func TestAssistantRouterRegistration(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}
	var allRouters *ast.FuncDecl
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && function.Name.Name == "AllRouters" {
			allRouters = function
			break
		}
	}
	if allRouters == nil {
		t.Fatal("function AllRouters not found")
	}
	expected := map[string]int{
		"AssistantApiRoute":             0,
		"HealthCheckRoutes":             0,
		"AssistantConversationApiRoute": 0,
		"AssistantDeploymentApiRoute":   0,
		"TalkApiRoute":                  0,
		"KnowledgeApiRoute":             0,
		"DocumentApiRoute":              0,
	}
	var knowledgeGuard *ast.IfStmt
	routePositions := map[string]token.Pos{
		"KnowledgeApiRoute": token.NoPos,
		"DocumentApiRoute":  token.NoPos,
	}
	ast.Inspect(allRouters.Body, func(node ast.Node) bool {
		if statement, ok := node.(*ast.IfStmt); ok {
			if condition, ok := statement.Cond.(*ast.BinaryExpr); ok {
				if selector, ok := condition.X.(*ast.SelectorExpr); ok && selector.Sel.Name == "Opensearch" {
					knowledgeGuard = statement
				}
			}
		}
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		function, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		name := function.Sel.Name
		if _, tracked := expected[name]; tracked {
			expected[name]++
		}
		if _, tracked := routePositions[name]; tracked {
			routePositions[name] = call.Pos()
		}
		return true
	})
	for name, count := range expected {
		if count != 1 {
			t.Fatalf("%s calls = %d, want 1", name, count)
		}
	}
	if knowledgeGuard == nil {
		t.Fatal("OpenSearch knowledge-route guard not found")
	}
	for _, route := range []string{"KnowledgeApiRoute", "DocumentApiRoute"} {
		position := routePositions[route]
		if position == token.NoPos || position < knowledgeGuard.Body.Pos() || position > knowledgeGuard.Body.End() {
			t.Fatalf("%s is not guarded by OpenSearch availability", route)
		}
	}
}

func TestKnowledgeRoutesReceiveRapidaClient(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}
	wanted := map[string]bool{
		"KnowledgeApiRoute": false,
		"DocumentApiRoute":  false,
	}

	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		function, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		name := function.Sel.Name
		if _, ok := wanted[name]; !ok || len(call.Args) == 0 {
			return true
		}
		selector, ok := call.Args[len(call.Args)-1].(*ast.SelectorExpr)
		identifier, identifierOK := selector.X.(*ast.Ident)
		wanted[name] = ok && identifierOK && identifier.Name == "g" && selector.Sel.Name == "Clients"
		return true
	})

	for name, found := range wanted {
		if !found {
			t.Fatalf("%s does not receive g.Clients", name)
		}
	}
}

func TestMainDefersCloseBeforeInitialization(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}
	var main *ast.FuncDecl
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && function.Name.Name == "main" {
			main = function
			break
		}
	}
	if main == nil {
		t.Fatal("function main not found")
	}
	var loggingPosition, closePosition, initPosition token.Pos
	closeCount := 0
	ast.Inspect(main.Body, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.CallExpr:
			function, ok := value.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch function.Sel.Name {
			case "Logging":
				loggingPosition = value.Pos()
			case "Init":
				initPosition = value.Pos()
			}
		case *ast.DeferStmt:
			function, ok := value.Call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			receiver, receiverOK := function.X.(*ast.Ident)
			if receiverOK && receiver.Name == "appRunner" && function.Sel.Name == "Close" {
				closePosition = value.Pos()
				closeCount++
			}
		}
		return true
	})
	if closeCount != 1 {
		t.Fatalf("deferred Close calls = %d, want 1", closeCount)
	}
	if loggingPosition == 0 || initPosition == 0 || !(loggingPosition < closePosition && closePosition < initPosition) {
		t.Fatalf("startup positions logging=%d deferred-close=%d init=%d", loggingPosition, closePosition, initPosition)
	}
}

func TestMainLogsBeforeEveryPanic(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}
	var main *ast.FuncDecl
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && function.Name.Name == "main" {
			main = function
			break
		}
	}
	if main == nil {
		t.Fatal("function main not found")
	}
	statementCallName := func(statement ast.Stmt) string {
		expression, ok := statement.(*ast.ExprStmt)
		if !ok {
			return ""
		}
		call, ok := expression.X.(*ast.CallExpr)
		if !ok {
			return ""
		}
		switch function := call.Fun.(type) {
		case *ast.Ident:
			return function.Name
		case *ast.SelectorExpr:
			return function.Sel.Name
		default:
			return ""
		}
	}
	panicCount := 0
	ast.Inspect(main.Body, func(node ast.Node) bool {
		block, ok := node.(*ast.BlockStmt)
		if !ok {
			return true
		}
		for index, statement := range block.List {
			if statementCallName(statement) != "panic" {
				continue
			}
			panicCount++
			logged := false
			for previous := 0; previous < index; previous++ {
				switch statementCallName(block.List[previous]) {
				case "Error", "Errorf", "Printf", "Println":
					logged = true
				}
			}
			if !logged {
				t.Errorf("panic at position %d has no preceding log in its error branch", statement.Pos())
			}
		}
		return true
	})
	if panicCount == 0 {
		t.Fatal("main contains no panic paths")
	}
}

func TestResolveConfigDoesNotExitProcess(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}
	var resolveConfig *ast.FuncDecl
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && function.Name.Name == "ResolveConfig" {
			resolveConfig = function
			break
		}
	}
	if resolveConfig == nil {
		t.Fatal("function ResolveConfig not found")
	}
	ast.Inspect(resolveConfig.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		function, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if name := function.Sel.Name; name == "Fatal" || name == "Fatalf" {
			t.Fatalf("ResolveConfig calls %s instead of returning the error", name)
		}
		return true
	})
}

func TestGRPCTransportContract(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}
	tests := []struct {
		name     string
		chain    string
		expected []string
	}{
		{
			name:  "unary",
			chain: "ChainUnaryInterceptor",
			expected: []string{
				"NewRequestLoggerUnaryServerMiddleware",
				"NewRecoveryUnaryServerMiddleware",
				"NewProjectUnaryMiddleware",
				"NewOrganizationUnaryMiddleware",
				"NewServiceUnaryMiddleware",
				"NewUserUnaryMiddleware",
				"NewPolicyUnaryMiddleware",
				"NewClientInformationUnaryServerMiddleware",
			},
		},
		{
			name:  "stream",
			chain: "ChainStreamInterceptor",
			expected: []string{
				"NewRequestLoggerStreamServerMiddleware",
				"NewRecoveryStreamServerMiddleware",
				"NewProjectStreamMiddleware",
				"NewOrganizationStreamMiddleware",
				"NewServiceStreamMiddleware",
				"NewUserStreamMiddleware",
				"NewPolicyStreamMiddleware",
				"NewClientInformationStreamServerMiddleware",
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			actual := interceptorChain(t, file, test.chain)
			if !slices.Equal(actual, test.expected) {
				t.Fatalf("interceptor chain = %v, want %v", actual, test.expected)
			}
		})
	}
}

func TestGRPCWebSocketTransportContract(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}
	var serve *ast.FuncDecl
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && function.Name.Name == "serve" {
			serve = function
			break
		}
	}
	if serve == nil {
		t.Fatal("function serve not found")
	}

	webSocketsEnabled := false
	webSocketRoute := false
	webSocketOriginConfigured := false
	webSocketReadLimitConfigured := false
	ast.Inspect(serve.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		function, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch function.Sel.Name {
		case "WithWebsockets":
			if len(call.Args) == 1 {
				value, ok := call.Args[0].(*ast.Ident)
				webSocketsEnabled = ok && value.Name == "true"
			}
		case "WithWebsocketOriginFunc":
			webSocketOriginConfigured = true
		case "WithWebsocketsMessageReadLimit":
			webSocketReadLimitConfigured = true
		case "HTTP1HeaderField":
			if len(call.Args) == 2 {
				name, nameOK := call.Args[0].(*ast.BasicLit)
				value, valueOK := call.Args[1].(*ast.BasicLit)
				webSocketRoute = webSocketRoute || nameOK && valueOK &&
					name.Value == `"sec-websocket-protocol"` && value.Value == `"grpc-websockets"`
			}
		}
		return true
	})
	if !webSocketsEnabled {
		t.Fatal("gRPC-Web server does not enable WebSocket transport")
	}
	if !webSocketRoute {
		t.Fatal("connection multiplexer does not route grpc-websockets traffic")
	}
	if !webSocketOriginConfigured {
		t.Fatal("gRPC-Web server does not configure WebSocket origin handling")
	}
	if !webSocketReadLimitConfigured {
		t.Fatal("gRPC-Web server does not configure a WebSocket read limit")
	}
}

func TestHTTPAuthenticationContract(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}
	var main *ast.FuncDecl
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && function.Name.Name == "main" {
			main = function
			break
		}
	}
	if main == nil {
		t.Fatal("function main not found")
	}
	var chains [][]string
	ast.Inspect(main.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		function, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if function.Sel.Name != "Use" {
			return true
		}
		chain := interceptorNames(t, call.Args)
		for _, name := range chain {
			if name == "NewProjectHTTPMiddleware" {
				chains = append(chains, chain)
				break
			}
		}
		return true
	})
	if len(chains) != 1 {
		t.Fatalf("HTTP authentication chains = %d, want 1", len(chains))
	}
	expected := []string{
		"NewProjectHTTPMiddleware",
		"NewOrganizationHTTPMiddleware",
		"NewServiceHTTPMiddleware",
		"NewUserHTTPMiddleware",
		"NewPolicyHTTPMiddleware",
	}
	if !slices.Equal(chains[0], expected) {
		t.Fatalf("HTTP authentication chain = %v, want %v", chains[0], expected)
	}
}

func TestGRPCPolicyLifecycle(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}
	var main *ast.FuncDecl
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && function.Name.Name == "main" {
			main = function
			break
		}
	}
	if main == nil {
		t.Fatal("function main not found")
	}
	positions := map[string][]token.Pos{}
	for _, name := range []string{"NewAssistantAuthorizationPolicy", "NewServer", "AllRouters", "Listen"} {
		positions[name] = nil
	}
	ast.Inspect(main.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		function, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		name := function.Sel.Name
		if _, tracked := positions[name]; tracked {
			positions[name] = append(positions[name], call.Pos())
		}
		return true
	})
	for name, calls := range positions {
		if len(calls) != 1 {
			t.Fatalf("%s calls = %d, want 1", name, len(calls))
		}
	}
	policyPosition := positions["NewAssistantAuthorizationPolicy"][0]
	serverPosition := positions["NewServer"][0]
	routerPosition := positions["AllRouters"][0]
	listenerPosition := positions["Listen"][0]
	if !(policyPosition < serverPosition && serverPosition < routerPosition && routerPosition < listenerPosition) {
		t.Fatalf("startup positions policy=%d server=%d routers=%d listener=%d", policyPosition, serverPosition, routerPosition, listenerPosition)
	}
}

func TestMainHandlesAllEngineFailure(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}
	var main *ast.FuncDecl
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && function.Name.Name == "main" {
			main = function
			break
		}
	}
	if main == nil {
		t.Fatal("function main not found")
	}
	handled := false
	ast.Inspect(main.Body, func(node ast.Node) bool {
		statement, ok := node.(*ast.IfStmt)
		if !ok {
			return true
		}
		assignment, ok := statement.Init.(*ast.AssignStmt)
		if !ok || len(assignment.Rhs) != 1 {
			return true
		}
		call, ok := assignment.Rhs[0].(*ast.CallExpr)
		if !ok {
			return true
		}
		function, ok := call.Fun.(*ast.SelectorExpr)
		if ok && function.Sel.Name == "AllEngine" {
			handled = true
		}
		return true
	})
	if !handled {
		t.Fatal("main does not handle AllEngine failure")
	}
}

func TestInitDoesNotRegisterAuditActorCallbacks(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		function, ok := call.Fun.(*ast.SelectorExpr)
		if ok && function.Sel.Name == "RegisterAuditActorCallbacks" {
			t.Fatal("Init registers removed audit actor callbacks")
		}
		return true
	})
}

func TestAssistantDerivesServiceAuthenticationKeyAtConsumers(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}
	resolverCalls := 0
	keyCalls := 0
	ast.Inspect(file, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)
		if ok {
			value := strings.ToLower(literal.Value)
			if strings.Contains(value, "root") && strings.Contains(value, "fingerprint") {
				t.Fatal("root-secret fingerprint logging restored")
			}
		}
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		function, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch function.Sel.Name {
		case "ServiceAuthenticationKey":
			keyCalls++
		case "NewServicePrincipalResolver":
			resolverCalls++
			if len(call.Args) != 2 {
				t.Fatalf("NewServicePrincipalResolver args = %d, want 2", len(call.Args))
			}
			keyCall, ok := call.Args[1].(*ast.CallExpr)
			if !ok {
				t.Fatal("NewServicePrincipalResolver key is not a direct ServiceAuthenticationKey call")
			}
			keyFunction, ok := keyCall.Fun.(*ast.SelectorExpr)
			if !ok || keyFunction.Sel.Name != "ServiceAuthenticationKey" {
				t.Fatal("NewServicePrincipalResolver key is not a direct ServiceAuthenticationKey call")
			}
		}
		return true
	})
	if resolverCalls != 3 || keyCalls != 3 {
		t.Fatalf("NewServicePrincipalResolver calls = %d, ServiceAuthenticationKey calls = %d, want 3 each", resolverCalls, keyCalls)
	}
}

func TestUsesRapidaAuthenticationClient(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "assistant.go", nil, 0)
	if err != nil {
		t.Fatalf("parse assistant.go: %v", err)
	}
	constructedClients := 0
	resolverCalls := 0
	sharedClientCalls := 0
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		function, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch function.Sel.Name {
		case "NewAuthenticationClient":
			constructedClients++
		case "NewAuthenticationResolverClient":
			t.Fatal("removed authentication resolver client is constructed")
		case "NewProjectPrincipalResolver", "NewOrganizationPrincipalResolver", "NewUserPrincipalResolver":
			resolverCalls++
			if len(call.Args) != 1 {
				return true
			}
			authentication, ok := call.Args[0].(*ast.SelectorExpr)
			if !ok {
				return true
			}
			clients, clientsOK := authentication.X.(*ast.SelectorExpr)
			if !clientsOK {
				return true
			}
			appRunner, appRunnerOK := clients.X.(*ast.Ident)
			if appRunnerOK && authentication.Sel.Name == "Authentication" && clients.Sel.Name == "Clients" && appRunner.Name == "appRunner" {
				sharedClientCalls++
			}
		}
		return true
	})
	if constructedClients != 0 || resolverCalls != 9 || sharedClientCalls != resolverCalls {
		t.Fatalf("constructed clients = %d, resolver calls = %d, shared client calls = %d, want 0, 9, 9", constructedClients, resolverCalls, sharedClientCalls)
	}
}

func interceptorChain(t *testing.T, file *ast.File, chainName string) []string {
	t.Helper()
	var chains [][]string
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		function, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || function.Sel.Name != chainName {
			return true
		}
		chains = append(chains, interceptorNames(t, call.Args))
		return true
	})
	if len(chains) != 1 {
		t.Fatalf("found %d %s calls, want 1", len(chains), chainName)
	}
	return chains[0]
}

func interceptorNames(t *testing.T, arguments []ast.Expr) []string {
	t.Helper()
	names := make([]string, 0, len(arguments))
	for _, argument := range arguments {
		middleware, ok := argument.(*ast.CallExpr)
		if !ok {
			t.Fatalf("unsupported interceptor argument %T", argument)
		}
		function, ok := middleware.Fun.(*ast.SelectorExpr)
		if !ok {
			t.Fatalf("unsupported interceptor function %T", middleware.Fun)
		}
		names = append(names, function.Sel.Name)
	}
	return names
}
