package config

import (
	"bytes"
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
	"time"
)

var (
	testToken = strings.Repeat("t", 43)
	testKey   = bytes.Repeat([]byte{7}, 32)
	testKeyB  = base64.StdEncoding.EncodeToString(testKey)
)

func lookupIn(env map[string]string) LookupFunc {
	return func(name string) (string, bool) {
		v, ok := env[name]
		return v, ok
	}
}

func validEnv(overrides map[string]string) map[string]string {
	env := map[string]string{
		"INTERNAL_GRPC_TOKEN": testToken,
		"CURSOR_HMAC_KEYS":    "v1:" + testKeyB,

		"JWT_PRIVATE_KEY_FILE": "priv.pem",
		"JWT_PUBLIC_KEY_FILE":  "pub.pem",
		"SQS_QUEUE_URL":        "http://q/todo-events.fifo",
		"AWS_ENDPOINT_URL_SQS": "http://q",
	}
	for k, v := range overrides {
		env[k] = v
	}
	return env
}

func defaultCommon(httpAddr, dbPath string) Common {
	return Common{
		Env:               "prod",
		HTTPAddr:          httpAddr,
		DBPath:            dbPath,
		ValkeyAddr:        "valkey:6379",
		LogLevel:          "info",
		LogFormat:         "json",
		ShutdownTimeout:   15 * time.Second,
		InternalGRPCToken: testToken,
		APIUserRPS:        20,
		APIUserBurst:      40,
	}
}

func TestLoadAuthDefaults(t *testing.T) {
	got, err := LoadAuth(lookupIn(map[string]string{
		"INTERNAL_GRPC_TOKEN":  testToken,
		"JWT_PRIVATE_KEY_FILE": "priv.pem",
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := Auth{
		Common:            defaultCommon(":8081", "/data/auth.db"),
		GRPCAddr:          ":9091",
		JWTPrivateKeyFile: "priv.pem",
		AccessTokenTTL:    15 * time.Minute,
		RefreshTokenTTL:   168 * time.Hour,
		LoginAcctPerMin:   5,
		LoginIPPerMin:     20,
		RegisterIPPerMin:  10,
		RefreshIPPerMin:   60,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestLoadTodoDefaults(t *testing.T) {
	got, err := LoadTodo(lookupIn(validEnv(nil)))
	if err != nil {
		t.Fatal(err)
	}
	want := Todo{
		Common:           defaultCommon(":8082", "/data/todo.db"),
		CursorKeys:       []CursorKey{{Version: "v1", Key: testKey}},
		JWTPublicKeyFile: "pub.pem",
		AuthGRPCAddr:     "auth:9091",
		SQSQueueURL:      "http://q/todo-events.fifo",
		SQSEndpointURL:   "http://q",
		SQSDeadLetterURL: "http://q/todo-events-dlq.fifo",

		OutboxPollInterval: time.Second,

		TrashPurgeInterval: time.Hour,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestLoadOverrides(t *testing.T) {
	env := validEnv(map[string]string{
		"ENV":                          "dev",
		"HTTP_ADDR":                    ":1",
		"GRPC_ADDR":                    ":2",
		"DB_PATH":                      "x.db",
		"VALKEY_ADDR":                  "localhost:6379",
		"LOG_LEVEL":                    "debug",
		"LOG_FORMAT":                   "text",
		"SHUTDOWN_TIMEOUT":             "3s",
		"INTERNAL_GRPC_TOKEN_PREVIOUS": testToken,
		"RL_API_USER_RPS":              "1",
		"RL_API_USER_BURST":            "2",
		"RL_LOGIN_ACCT_PER_MIN":        "3",
		"RL_LOGIN_IP_PER_MIN":          "4",
		"RL_REGISTER_IP_PER_MIN":       "5",
		"RL_REFRESH_IP_PER_MIN":        "6",
		"ACCESS_TOKEN_TTL":             "1m",
		"REFRESH_TOKEN_TTL":            "2h",
		"JWT_PRIVATE_KEY_FILE":         "priv.pem",
		"JWT_PUBLIC_KEY_FILE":          "pub.pem",
		"AUTH_GRPC_ADDR":               "a:3",
		"SQS_QUEUE_URL":                "http://q/todo-events.fifo",
		"SQS_DLQ_URL":                  "http://q/dead.fifo",
		"OUTBOX_POLL_INTERVAL":         "2s",
		"AWS_ENDPOINT_URL_SQS":         "http://q",
		"TRASH_PURGE_INTERVAL":         "10m",
		"CURSOR_HMAC_KEYS":             "v2:" + testKeyB + ", v1:" + base64.RawURLEncoding.EncodeToString(testKey),
	})
	common := Common{
		Env: "dev", HTTPAddr: ":1", DBPath: "x.db", ValkeyAddr: "localhost:6379",
		LogLevel: "debug", LogFormat: "text", ShutdownTimeout: 3 * time.Second,
		InternalGRPCToken: testToken, InternalGRPCTokenPrevious: testToken,
		APIUserRPS: 1, APIUserBurst: 2,
	}

	auth, err := LoadAuth(lookupIn(env))
	if err != nil {
		t.Fatal(err)
	}
	wantAuth := Auth{
		Common: common, GRPCAddr: ":2", JWTPrivateKeyFile: "priv.pem", LoginAcctPerMin: 3, LoginIPPerMin: 4,
		RegisterIPPerMin: 5, RefreshIPPerMin: 6,
		AccessTokenTTL: time.Minute, RefreshTokenTTL: 2 * time.Hour,
	}
	if !reflect.DeepEqual(auth, wantAuth) {
		t.Errorf("got %+v, want %+v", auth, wantAuth)
	}

	todo, err := LoadTodo(lookupIn(env))
	if err != nil {
		t.Fatal(err)
	}
	wantTodo := Todo{
		Common:           common,
		CursorKeys:       []CursorKey{{Version: "v2", Key: testKey}, {Version: "v1", Key: testKey}},
		JWTPublicKeyFile: "pub.pem",
		AuthGRPCAddr:     "a:3",
		SQSQueueURL:      "http://q/todo-events.fifo",
		SQSEndpointURL:   "http://q",
		SQSDeadLetterURL: "http://q/dead.fifo",

		OutboxPollInterval: 2 * time.Second,

		TrashPurgeInterval: 10 * time.Minute,
	}
	if !reflect.DeepEqual(todo, wantTodo) {
		t.Errorf("got %+v, want %+v", todo, wantTodo)
	}
}

func TestLoadInvalid(t *testing.T) {
	short := base64.StdEncoding.EncodeToString(testKey[:31])
	tests := []struct {
		name, variable, value string
	}{
		{"env", "ENV", "staging"},
		{"log format", "LOG_FORMAT", "xml"},
		{"log level", "LOG_LEVEL", "loud"},
		{"duration syntax", "SHUTDOWN_TIMEOUT", "15"},
		{"duration zero", "SHUTDOWN_TIMEOUT", "0s"},
		{"duration negative", "SHUTDOWN_TIMEOUT", "-1s"},
		{"purge interval zero", "TRASH_PURGE_INTERVAL", "0s"},
		{"int syntax", "RL_API_USER_RPS", "fast"},
		{"int zero", "RL_API_USER_BURST", "0"},
		{"token missing", "INTERNAL_GRPC_TOKEN", ""},
		{"token short", "INTERNAL_GRPC_TOKEN", strings.Repeat("t", 42)},
		{"previous token short", "INTERNAL_GRPC_TOKEN_PREVIOUS", "short"},
		{"keys missing", "CURSOR_HMAC_KEYS", ""},
		{"key without version", "CURSOR_HMAC_KEYS", testKeyB},
		{"key bad version", "CURSOR_HMAC_KEYS", "x1:" + testKeyB},
		{"key empty", "CURSOR_HMAC_KEYS", "v1:"},
		{"key bad base64", "CURSOR_HMAC_KEYS", "v1:!!!"},
		{"key short", "CURSOR_HMAC_KEYS", "v1:" + short},
		{"duplicate version", "CURSOR_HMAC_KEYS", "v1:" + testKeyB + ",v1:" + testKeyB},
		{"trailing comma", "CURSOR_HMAC_KEYS", "v1:" + testKeyB + ","},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadTodo(lookupIn(validEnv(map[string]string{tt.variable: tt.value})))
			if err == nil || !strings.Contains(err.Error(), tt.variable+": ") {
				t.Errorf("error = %v, want one about %s", err, tt.variable)
			}
		})
	}
}

func TestLoadAuthInvalid(t *testing.T) {
	for _, name := range []string{
		"RL_LOGIN_ACCT_PER_MIN", "RL_LOGIN_IP_PER_MIN", "RL_REGISTER_IP_PER_MIN", "RL_REFRESH_IP_PER_MIN",
	} {
		_, err := LoadAuth(lookupIn(validEnv(map[string]string{name: "-1"})))
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("error = %v, want one about %s", err, name)
		}
	}
}

func TestLoadRequired(t *testing.T) {
	auth := func(l LookupFunc) error { _, err := LoadAuth(l); return err }
	todo := func(l LookupFunc) error { _, err := LoadTodo(l); return err }
	for name, load := range map[string]func(LookupFunc) error{
		"JWT_PRIVATE_KEY_FILE": auth,
		"JWT_PUBLIC_KEY_FILE":  todo,
		"SQS_QUEUE_URL":        todo,
	} {
		err := load(lookupIn(validEnv(map[string]string{name: ""})))
		if err == nil || !strings.Contains(err.Error(), name+": is required") {
			t.Errorf("error = %v, want %s: is required", err, name)
		}
	}
}

func TestLoadTokenTTLs(t *testing.T) {
	tests := []struct {
		name, access, refresh, variable string // variable is "" for success
	}{
		{"access below refresh", "59m", "1h", ""},
		{"equal", "1h", "1h", "ACCESS_TOKEN_TTL"},
		{"access above refresh", "2h", "1h", "ACCESS_TOKEN_TTL"},
		{"access above default refresh", "169h", "", "ACCESS_TOKEN_TTL"},
		{"refresh below default access", "", "1m", "ACCESS_TOKEN_TTL"},
		{"access zero", "0s", "", "ACCESS_TOKEN_TTL"},
		{"access negative", "-1m", "", "ACCESS_TOKEN_TTL"},
		{"refresh zero", "", "0s", "REFRESH_TOKEN_TTL"},
		{"minimum", "1s", "2s", ""},
		{"access below minimum", "999ms", "", "ACCESS_TOKEN_TTL"},
		{"refresh below minimum", "", "999ms", "REFRESH_TOKEN_TTL"},
		{"refresh without unit", "", "7", "REFRESH_TOKEN_TTL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadAuth(lookupIn(validEnv(map[string]string{
				"ACCESS_TOKEN_TTL": tt.access, "REFRESH_TOKEN_TTL": tt.refresh,
			})))
			switch {
			case tt.variable == "" && err != nil:
				t.Error(err)
			case tt.variable != "" && (err == nil || !strings.Contains(err.Error(), tt.variable+": ")):
				t.Errorf("error = %v, want one about %s", err, tt.variable)
			}
		})
	}
}

func TestCombinedError(t *testing.T) {
	_, err := LoadTodo(lookupIn(map[string]string{"ENV": "x", "LOG_FORMAT": "y"}))
	if err == nil {
		t.Fatal("want an error")
	}
	for _, name := range []string{"ENV", "LOG_FORMAT", "INTERNAL_GRPC_TOKEN", "CURSOR_HMAC_KEYS"} {
		if !strings.Contains(err.Error(), name+": ") {
			t.Errorf("error does not mention %s: %v", name, err)
		}
	}
}

func TestSecretsNotEchoed(t *testing.T) {
	const secret = "s3cr3tvalue"
	values := []string{
		secret,
		"v1:" + secret,
		secret + ":" + testKeyB,
		"v1:" + secret + "!",
		"v1:" + testKeyB + ",v1:" + secret,
	}
	for _, v := range values {
		_, err := LoadTodo(lookupIn(map[string]string{
			"INTERNAL_GRPC_TOKEN":          secret,
			"INTERNAL_GRPC_TOKEN_PREVIOUS": secret,
			"CURSOR_HMAC_KEYS":             v,
		}))
		if err == nil {
			t.Fatalf("%q: want an error", v)
		}
		if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), testKeyB) {
			t.Errorf("error echoes a secret: %v", err)
		}
	}
}
