package grpc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"

	authv1 "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/auth/v1"
)

func TestServiceTokenOnAStream(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		previous string
		values   []string
		code     codes.Code
	}{
		"current":                 {values: []string{bearerPrefix + currentToken}, code: codes.OK},
		"previous during rotate":  {previous: previousToken, values: []string{bearerPrefix + previousToken}, code: codes.OK},
		"previous after rotation": {values: []string{bearerPrefix + previousToken}, code: codes.Unauthenticated},
		"no scheme":               {values: []string{currentToken}, code: codes.Unauthenticated},
		"wrong scheme":            {values: []string{"Basic " + currentToken}, code: codes.Unauthenticated},
		"two values": {
			values: []string{bearerPrefix + currentToken, bearerPrefix + currentToken},
			code:   codes.Unauthenticated,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			conn := connect(t, &fake{}, ServerConfig{Reflection: true, PreviousToken: tt.previous})
			ctx := metadata.NewOutgoingContext(t.Context(), metadata.MD{authorizationKey: tt.values})
			_, err := listServices(ctx, conn)
			checkCode(t, err, tt.code)
		})
	}
}

func TestUUIDsOfAnyVersionAreLowercased(t *testing.T) {
	t.Parallel()
	svc := &fake{}
	users, ctx := client(t, svc)
	ids := []string{
		"00000000-0000-0000-0000-000000000000",
		"6BA7B810-9DAD-11D1-80B4-00C04FD430C8", // version 1
		"9F1C2B3A-4D5E-4F60-8A7B-1C2D3E4F5A6B", // version 4
		strings.ToUpper(aliceID),               // version 7
	}
	want := make([]string, len(ids))
	for i, id := range ids {
		want[i] = strings.ToLower(id)
		if _, err := users.GetUser(ctx, &authv1.GetUserRequest{UserId: id}); err != nil {
			t.Fatalf("GetUser(%s): %v", id, err)
		}
		checkArgs(t, svc, want[i])
	}
	if _, err := users.BatchGetUsers(ctx, &authv1.BatchGetUsersRequest{UserIds: ids}); err != nil {
		t.Fatalf("BatchGetUsers: %v", err)
	}
	checkArgs(t, svc, want...)
}

// A client that sends both members of the oneof can't make the service see
// both, because protobuf keeps only the last one.
func TestLookupUserWithBothMembersOnTheWire(t *testing.T) {
	t.Parallel()
	svc := &fake{}
	users, ctx := client(t, svc)
	req := byEmail("alice@example.com")
	second, err := proto.Marshal(byUsername("alice"))
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	req.ProtoReflect().SetUnknown(second)
	if _, err := users.LookupUser(ctx, req); err != nil {
		t.Fatalf("LookupUser: %v", err)
	}
	checkArgs(t, svc, "", "alice")
}

// The user message has no field that could carry the password hash.
func TestUserMessageFields(t *testing.T) {
	t.Parallel()
	fields := (&authv1.User{}).ProtoReflect().Descriptor().Fields()
	var got []string
	for i := range fields.Len() {
		got = append(got, string(fields.Get(i).Name()))
	}
	want := []string{"id", "email", "username", "display_name", "created_at"}
	if !slices.Equal(got, want) {
		t.Errorf("fields = %v, want %v", got, want)
	}
}

// TestTokenIsNeverRecorded isn't parallel, because it sets the global tracer
// provider.
func TestTokenIsNeverRecorded(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(provider)
	t.Cleanup(func() {
		otel.SetTracerProvider(noop.NewTracerProvider())
		if err := provider.Shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	})

	wrongToken := strings.Repeat("w", 43)
	logs := &syncBuffer{}
	// The subtest stops the server, which ends the spans and the logging.
	t.Run("calls", func(t *testing.T) {
		fail := errors.New("disk I/O error")
		panics := false
		svc := &fake{before: func(context.Context) error {
			if panics {
				panic("boom")
			}
			return fail
		}}
		conn := connect(t, svc, ServerConfig{
			PreviousToken: previousToken,
			Reflection:    true,
			Tracing:       true,
			Logger:        slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		})
		users := authv1.NewUserServiceClient(conn)
		for _, panics = range []bool{false, true} {
			for _, token := range []string{currentToken, previousToken, wrongToken} {
				want := codes.Internal
				if token == wrongToken {
					want = codes.Unauthenticated
				}
				for _, call := range calls(users) {
					checkCode(t, call(withToken(t.Context(), token)), want)
				}
			}
		}
	})

	spans := recorder.Ended()
	if len(spans) == 0 || logs.String() == "" {
		t.Fatalf("spans = %d, log = %q, want both", len(spans), logs.String())
	}
	recorded := logs.String()
	for _, s := range spans {
		recorded += fmt.Sprint(s.Name(), s.Attributes(), s.Events(), s.Status())
	}
	for _, secret := range []string{currentToken, previousToken, wrongToken, "Bearer", authorizationKey} {
		if strings.Contains(recorded, secret) {
			t.Errorf("the logs or spans hold %q: %s", secret, recorded)
		}
	}
}
