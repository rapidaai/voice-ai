// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package internal_transformer_sixtydb

import (
	"context"
	"fmt"

	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
)

const sixtyDBAttributeType = "type"

// NewSixtyDBTextToSpeech selects the transformer for the configured 60dB deployment.
func NewSixtyDBTextToSpeech(
	ctx context.Context,
	logger commons.Logger,
	credential *protos.VaultCredential,
	onPacket func(...internal_type.Packet) error,
	options utils.Option,
) (internal_type.TextToSpeechTransformer, error) {
	providerOptions, err := NewSixtyDBOption(credential, options)
	if err != nil {
		return nil, err
	}
	if onPacket == nil {
		return nil, fmt.Errorf("60db-tts: packet callback is required")
	}

	switch providerOptions.deploymentType {
	case sixtyDBDeploymentKaak:
		return newSixtyDBKaakTTS(ctx, logger, providerOptions, onPacket)
	case sixtyDBDeploymentCloud:
		return newSixtyDBCloudTTS(ctx, logger, providerOptions, onPacket)
	default:
		return nil, fmt.Errorf("60db-tts: unsupported deployment_type %q", providerOptions.deploymentType)
	}
}
