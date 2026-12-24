// Package gokitgrpc proves that go-kit's gRPC transport works with grpc-go and
// the generated auth.v1 code, and shows the pattern that the auth and todo
// services follow. Its tests are a regression test for that stack.
//
// It covers GetUser and LookupUser of auth.v1.UserService. It isn't production
// code: README.md says what was proven and what is left out.
package gokitgrpc
