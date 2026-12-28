// Package apidoc holds concrete response types for Swagger, which cannot read the generic Envelope.
package apidoc

import "github.com/Dzdrgl/go-auth-api/internal/modules/auth/dto"

type TokenEnvelope struct {
	Data dto.TokenResponse `json:"data"`
} // @name TokenEnvelope
