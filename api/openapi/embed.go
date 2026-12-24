// Package openapi holds the OpenAPI specs of the services, for serving them.
package openapi

import _ "embed"

// AuthYAML is the spec of the auth service.
//
//go:embed auth.yaml
var AuthYAML []byte

// TodoYAML is the spec of the todo service.
//
//go:embed todo.yaml
var TodoYAML []byte
