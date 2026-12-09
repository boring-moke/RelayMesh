package sdk

import _ "embed"

// OpenAPISpec holds the embedded OpenAPI 3.1 YAML specification for the Local Control API v1.
//
//go:embed openapi.yaml
var OpenAPISpec []byte
