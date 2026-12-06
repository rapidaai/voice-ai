// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>

// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package authorizer

import (
	"github.com/rapidaai/pkg/authentication"
	pkg_errors "github.com/rapidaai/pkg/errors"
)

// RouteAuthorizer evaluates one immutable Principal against one typed route policy.
type RouteAuthorizer struct{}

// Authorize evaluates public, disabled, authenticated, permission, and alternative admission.
func (RouteAuthorizer) Authorize(principal *authentication.Principal, policy RoutePolicy) error {
	if policy.Validate() != nil {
		return pkg_errors.RouteAuthorizationDeniedError{}
	}
	if policy.Authorization == AuthorizationPublic {
		return nil
	}
	if policy.Authorization == AuthorizationDisabled {
		return pkg_errors.RouteAuthorizationDisabledError{}
	}
	if principal == nil || !policy.authorizes(*principal) {
		return pkg_errors.RouteAuthorizationDeniedError{}
	}
	return nil
}
