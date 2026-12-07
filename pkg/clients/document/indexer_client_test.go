package document_client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rapidaai/config"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/clients"
	"github.com/rapidaai/pkg/commons"
	pkg_errors "github.com/rapidaai/pkg/errors"
	"github.com/rapidaai/protos"
)

func TestIndexerServiceClientDoesNotLogRequestBody(t *testing.T) {
	const sensitiveIndexType = "customer-secret-index"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"success":true}`))
	}))
	defer server.Close()

	logDir := t.TempDir()
	logger, err := commons.NewApplicationLogger(
		commons.Name("document-client"),
		commons.Path(logDir),
		commons.Level("debug"),
		commons.EnableConsole(false),
		commons.EnableFile(true),
	)
	if err != nil {
		t.Fatal(err)
	}

	auth, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 11},
		authentication.Tenant{OrganizationID: 7, ProjectID: 11},
		authentication.Proof{
			Method:   authentication.AuthenticationProjectCredential,
			Audience: authentication.AudienceManagement,
			Reference: authentication.ProofReference{
				Type:  authentication.ProofReferenceCredential,
				Value: "11",
			},
		},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.AppConfig{
		Name:      "web-api",
		ServiceID: 41,
		Secret:    "secret",
		Document:  config.ServiceHostConfig{Host: server.URL},
	}
	client := &indexerServiceClient{
		InternalClient: clients.NewInternalClient(cfg, "document-api", logger, nil),
		cfg:            cfg,
		logger:         logger,
		client:         server.Client(),
	}

	_, err = client.IndexKnowledgeDocument(
		context.Background(),
		auth,
		&protos.IndexKnowledgeDocumentRequest{IndexType: sensitiveIndexType},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := logger.Sync(); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(filepath.Join(logDir, "document-client.log"))
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(contents), sensitiveIndexType) {
		t.Fatal("document client logged the request body")
	}
}

func TestIndexerServiceClientStopsBeforeHTTPOnAuthError(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	client := &indexerServiceClient{
		InternalClient: clients.NewInternalClient(&config.AppConfig{Secret: "secret"}, "test-api", logger, nil),
		cfg:            &config.AppConfig{},
		logger:         logger,
	}
	_, err = client.IndexKnowledgeDocument(context.Background(), authentication.Principal{}, &protos.IndexKnowledgeDocumentRequest{})
	if _, ok := err.(pkg_errors.AuthenticationPrincipalInvalidError); !ok {
		t.Fatalf("IndexKnowledgeDocument() error = %v", err)
	}
}
