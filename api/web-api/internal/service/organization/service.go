package internal_organization_service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	internal_services "github.com/rapidaai/api/web-api/internal/service"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/connectors"
)

func NewOrganizationService(logger commons.Logger, postgres connectors.PostgresConnector) internal_services.OrganizationService {
	return &organizationService{
		logger:   logger,
		postgres: postgres,
	}
}

type organizationService struct {
	logger         commons.Logger
	postgres       connectors.PostgresConnector
	fingerprintKey []byte
}

func (oS *organizationService) fingerprint(rawKey string) (string, error) {
	if len(oS.fingerprintKey) == 0 || strings.TrimSpace(rawKey) == "" {
		return "", errors.New("organization credential fingerprint key and credential are required")
	}
	mac := hmac.New(sha256.New, oS.fingerprintKey)
	_, _ = mac.Write([]byte(rawKey))
	return hex.EncodeToString(mac.Sum(nil)), nil
}
