package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/rapidaai/config"
	"github.com/rapidaai/pkg/authentication"
	authentication_jwt "github.com/rapidaai/pkg/authentication/jwt"
	"github.com/rapidaai/pkg/types"
	"github.com/rapidaai/protos"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gopkg.in/yaml.v3"
)

const webConfigPath = "/workspace/config/web.yml"

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	connection, err := grpc.NewClient("web-api:9001", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		panic(fmt.Errorf("connect to web-api: %w", err))
	}
	defer connection.Close()

	client := protos.NewProductUsageServiceClient(connection)
	webConfig, err := os.ReadFile(webConfigPath)
	if err != nil {
		panic(fmt.Errorf("read web-api config: %w", err))
	}
	var appConfig config.AppConfig
	if err := yaml.Unmarshal(webConfig, &appConfig); err != nil {
		panic(fmt.Errorf("parse web-api config: %w", err))
	}
	issuer, err := authentication_jwt.NewIssuer("web-api", appConfig.ServiceAuthenticationKey())
	if err != nil {
		panic(fmt.Errorf("create internal service assertion issuer: %w", err))
	}
	requests := []struct {
		name    string
		subject authentication.Identity
	}{
		{
			name:    "delegated user",
			subject: authentication.Identity{Type: authentication.IdentityUser, ID: 1},
		},
		{
			name:    "delegated project",
			subject: authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 1},
		},
	}

	for _, request := range requests {
		assertion, issueErr := issuer.Issue(request.subject, authentication.Tenant{OrganizationID: 1, ProjectID: 1}, nil)
		if issueErr != nil {
			panic(fmt.Errorf("issue %s service assertion: %w", request.name, issueErr))
		}
		requestContext := metadata.NewOutgoingContext(ctx, metadata.Pairs(types.SERVICE_SCOPE_KEY, assertion))
		response, callErr := client.CreateProductUsage(requestContext, &protos.CreateProductUsageRequest{
			UsageType:  string(types.ProductUsageLLMDuration),
			Usages:     int64(time.Second),
			Unit:       string(types.ProductUsageUnitNanosecond),
			OccurredAt: timestamppb.Now(),
		})
		if callErr != nil {
			panic(fmt.Errorf("create product usage with %s: %w", request.name, callErr))
		}
		if !response.GetSuccess() || response.GetData().GetId() == 0 {
			panic(fmt.Errorf("create product usage with %s returned success=%t id=%d", request.name, response.GetSuccess(), response.GetData().GetId()))
		}
		fmt.Printf("%s product usage authentication passed\n", request.name)
	}
}
