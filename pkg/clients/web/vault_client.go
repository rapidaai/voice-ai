// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.
package web_client

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/rapidaai/config"
	"github.com/rapidaai/pkg/authentication"
	clients "github.com/rapidaai/pkg/clients"
	commons "github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/connectors"
	vault_api "github.com/rapidaai/protos"
)

type VaultClient interface {
	GetCredential(ctx context.Context, auth authentication.Principal, vaultId uint64) (*vault_api.VaultCredential, error)
	GetOauth2Credential(ctx context.Context, auth authentication.Principal, vaultId uint64) (*vault_api.VaultCredential, error)
}

const vaultCredentialRequestTimeout = 5 * time.Second

type vaultServiceClient struct {
	clients.InternalClient
	cfg         *config.AppConfig
	logger      commons.Logger
	vaultClient vault_api.VaultServiceClient
}

func NewVaultClientGRPC(cfg *config.AppConfig, logger commons.Logger, redis connectors.RedisConnector) VaultClient {
	conn, err := grpc.NewClient(cfg.Web.Host, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logger.Errorf("Unable to create connection for vault api %v", err)
	}
	return NewVaultClientWithClient(cfg, logger, redis, vault_api.NewVaultServiceClient(conn))
}

// NewVaultClientWithClient creates a vault client using the provided gRPC client.
func NewVaultClientWithClient(cfg *config.AppConfig, logger commons.Logger, redis connectors.RedisConnector, vaultClient vault_api.VaultServiceClient) VaultClient {
	return &vaultServiceClient{
		clients.NewWebInternalClient(cfg, logger, redis),
		cfg,
		logger,
		vaultClient,
	}
}

func (client *vaultServiceClient) GetOauth2Credential(c context.Context,
	auth authentication.Principal, vaultId uint64) (*vault_api.VaultCredential, error) {
	start := time.Now()
	authContext, err := client.WithAuth(c, auth)
	if err != nil {
		return nil, err
	}

	data := &vault_api.VaultCredential{}
	// Call the vault service to fetch data
	res, err := client.vaultClient.GetOauth2Credential(authContext, &vault_api.GetCredentialRequest{
		VaultId: vaultId,
	})
	if err != nil {
		client.logger.Errorf("Failed to get credentials from vault service: %v", err)
		return nil, err
	}

	// Check if the request was successful
	if res.GetSuccess() {
		if res.GetData() != nil {
			// Cache the fetched data
			// client.Cache(c, cacheKey, res.GetData())
		}
		client.logger.Benchmark("vaultServiceClient.GetOauth2Credential", time.Since(start))
		return res.GetData(), nil
	}

	// Handle error response from vault service
	if res.GetError() != nil {
		errMsg := fmt.Sprintf("Failed to get credentials from vault service: %s", res.GetError().HumanMessage)
		client.logger.Errorf("%s", errMsg)
		return nil, errors.New(errMsg)
	}
	// Log benchmarking information
	client.logger.Benchmark("vaultServiceClient.GetOauth2Credential", time.Since(start))
	return data, nil
}

func (client *vaultServiceClient) GetCredential(c context.Context, auth authentication.Principal, vaultId uint64) (*vault_api.VaultCredential, error) {
	start := time.Now()
	requestContext, cancel := context.WithTimeout(c, vaultCredentialRequestTimeout)
	defer cancel()
	authContext, err := client.WithAuth(requestContext, auth)
	if err != nil {
		return nil, err
	}
	res, err := client.vaultClient.GetCredential(authContext, &vault_api.GetCredentialRequest{VaultId: vaultId})
	if err != nil {
		client.logger.Errorf("Failed to get credentials from vault service: %v", err)
		return nil, err
	}
	if res.GetSuccess() && res.GetData() != nil {
		client.logger.Benchmark("vaultServiceClient.GetCredential", time.Since(start))
		return res.GetData(), nil
	}
	if res.GetError() != nil {
		return nil, fmt.Errorf("failed to get credential: %s", res.GetError().HumanMessage)
	}
	client.logger.Benchmark("vaultServiceClient.GetCredential", time.Since(start))
	return nil, errors.New("failed to get credentials from vault service")
}
