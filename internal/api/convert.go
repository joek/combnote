// Package api contains the code generated from the API spec.
package api

import openapi_types "github.com/oapi-codegen/runtime/types"

// Email converts an address to the generated type. It returns an error for
// addresses that this type would refuse to send.
func Email(address string) (openapi_types.Email, error) {
	email := openapi_types.Email(address)
	_, err := email.MarshalJSON()
	return email, err
}
