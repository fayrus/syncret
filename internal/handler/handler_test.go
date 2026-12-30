package handler

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/fayrus/syncret/internal/config"
)

// ── mock clients ─────────────────────────────────────────────────────────────

type mockSecrets struct {
	values    map[string]string
	getErr    error
	putErr    error
	putArns   []string
	putSource map[string]any
	unchanged bool
}

func (m *mockSecrets) GetSecretString(_ context.Context, arn string) (string, error) {
	if m.getErr != nil {
		return "", m.getErr
	}
	return m.values[arn], nil
}

func (m *mockSecrets) MergeAndPutSecret(_ context.Context, targetARN string, sourceData map[string]any, _ []string) (bool, error) {
	m.putArns = append(m.putArns, targetARN)
	m.putSource = sourceData
	if m.putErr != nil {
		return false, m.putErr
	}
	return !m.unchanged, nil
}

type mockECS struct {
	updateCalls []string
	updateErr   error
}

func (m *mockECS) ForceNewDeployment(_ context.Context, _ string, services []string) error {
	m.updateCalls = append(m.updateCalls, services...)
	return m.updateErr
}

// ── helpers ───────────────────────────────────────────────────────────────────

const (
	sourceARN = "arn:aws:secretsmanager:us-east-1:123:secret/source"
	targetARN = "arn:aws:secretsmanager:us-east-1:123:secret/target"
)

func baseConfig() *config.Config {
	return &config.Config{
		SecretARN:        sourceARN,
		AWSRegion:        "us-east-1",
		TargetSecretARN:  targetARN,
		TargetSecretKeys: []string{"password"},
	}
}

func withECS(c *config.Config, services ...string) *config.Config {
	c.ECSForceDeploy = true
	c.ECSCluster = "my-cluster"
	c.ECSServices = services
	return c
}

func ecsOnlyConfig(services ...string) *config.Config {
	return withECS(&config.Config{
		SecretARN: sourceARN,
		AWSRegion: "us-east-1",
	}, services...)
}

func rotationEvent(eventName, secretARN string) []byte {
	evt := map[string]any{
		"source":      "aws.secretsmanager",
		"detail-type": "AWS API Call via CloudTrail",
		"time":        "2026-01-01T00:00:00Z",
		"detail": map[string]any{
			"eventSource": "secretsmanager.amazonaws.com",
			"eventName":   eventName,
			"requestParameters": map[string]any{
				"secretId": secretARN,
			},
		},
	}
	b, _ := json.Marshal(evt)
	return b
}

func serviceEvent(eventName, secretARN string) []byte {
	evt := map[string]any{
		"source":      "aws.secretsmanager",
		"detail-type": "AWS Service Event via CloudTrail",
		"time":        "2026-01-01T00:00:00Z",
		"detail": map[string]any{
			"eventSource":       "secretsmanager.amazonaws.com",
			"eventName":         eventName,
			"requestParameters": nil,
			"additionalEventData": map[string]any{
				"SecretId": secretARN,
			},
		},
	}
	b, _ := json.Marshal(evt)
	return b
}

func secretJSON(m map[string]any) string {
	b, _ := json.Marshal(m)
	return string(b)
}

func makeDeps(sm *mockSecrets, ecsClient *mockECS) Dependencies {
	return Dependencies{
		Secrets: sm,
		ECS:     ecsClient,
	}
}

// ── tests ─────────────────────────────────────────────────────────────────────

func TestHandle(t *testing.T) {
	sourceSecret := secretJSON(map[string]any{"username": "app", "password": "newpass"})
	targetSecret := secretJSON(map[string]any{
		"host": "db.example.com", "port": "5432", "dbname": "mydb",
		"username": "app", "password": "old",
	})

	tests := []struct {
		name         string
		cfg          *config.Config
		payload      []byte
		secretValues map[string]string
		getErr       error
		putErr       error
		ecsUpdateErr error
		wantErr      bool
		wantECSCalls int
		wantPutCalls int
	}{
		{
			name:         "RotationSucceeded updates target secret",
			cfg:          baseConfig(),
			payload:      serviceEvent("RotationSucceeded", sourceARN),
			wantPutCalls: 1,
		},
		{
			name:         "PutSecretValue updates target secret",
			cfg:          baseConfig(),
			payload:      rotationEvent("PutSecretValue", sourceARN),
			wantPutCalls: 1,
		},
		{
			name:         "RotationFailed skips target update and redeploy",
			cfg:          baseConfig(),
			payload:      serviceEvent("RotationFailed", sourceARN),
			wantECSCalls: 0,
			wantPutCalls: 0,
		},
		{
			name:         "ECS force deploy enabled updates target secret and redeploys",
			cfg:          withECS(baseConfig(), "syncret-db"),
			payload:      serviceEvent("RotationSucceeded", sourceARN),
			secretValues: map[string]string{sourceARN: sourceSecret, targetARN: targetSecret},
			wantECSCalls: 1,
			wantPutCalls: 1,
		},
		{
			name:         "ECS force deploy disabled skips redeploy",
			cfg:          baseConfig(),
			payload:      serviceEvent("RotationSucceeded", sourceARN),
			wantECSCalls: 0,
			wantPutCalls: 1,
		},
		{
			name:         "get source secret error stops pipeline",
			cfg:          withECS(baseConfig(), "syncret-db"),
			payload:      serviceEvent("RotationSucceeded", sourceARN),
			getErr:       errors.New("access denied"),
			wantErr:      true,
			wantECSCalls: 0,
			wantPutCalls: 0,
		},
		{
			name:         "target secret update error stops before ECS",
			cfg:          withECS(baseConfig(), "syncret-db"),
			payload:      serviceEvent("RotationSucceeded", sourceARN),
			putErr:       errors.New("throttled"),
			wantErr:      true,
			wantECSCalls: 0,
			wantPutCalls: 1,
		},
		{
			name:         "RotationSucceeded for another secret is ignored",
			cfg:          baseConfig(),
			payload:      serviceEvent("RotationSucceeded", "arn:aws:secretsmanager:us-east-1:123:secret/other"),
			wantErr:      false,
			wantECSCalls: 0,
			wantPutCalls: 0,
		},
		{
			name:         "PutSecretValue for another secret is ignored",
			cfg:          baseConfig(),
			payload:      rotationEvent("PutSecretValue", "arn:aws:secretsmanager:us-east-1:123:secret/other"),
			wantErr:      false,
			wantECSCalls: 0,
			wantPutCalls: 0,
		},
		{
			name:         "invalid payload returns error",
			cfg:          baseConfig(),
			payload:      []byte(`{bad json}`),
			wantErr:      true,
			wantECSCalls: 0,
			wantPutCalls: 0,
		},
		{
			name:         "ecs error is returned",
			cfg:          withECS(baseConfig(), "syncret-db"),
			payload:      serviceEvent("RotationSucceeded", sourceARN),
			ecsUpdateErr: errors.New("throttled"),
			wantErr:      true,
			wantECSCalls: 1,
			wantPutCalls: 1,
		},
		{
			name:         "multiple ECS services all redeployed",
			cfg:          withECS(baseConfig(), "api", "worker"),
			payload:      serviceEvent("RotationSucceeded", sourceARN),
			wantECSCalls: 2,
			wantPutCalls: 1,
		},
		{
			name:         "ECS-only config skips secret update",
			cfg:          ecsOnlyConfig("app"),
			payload:      rotationEvent("PutSecretValue", sourceARN),
			wantECSCalls: 1,
			wantPutCalls: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values := tt.secretValues
			if values == nil {
				values = map[string]string{sourceARN: sourceSecret, targetARN: targetSecret}
			}

			sm := &mockSecrets{values: values, getErr: tt.getErr, putErr: tt.putErr}
			ecsClient := &mockECS{updateErr: tt.ecsUpdateErr}
			deps := makeDeps(sm, ecsClient)

			err := handle(context.Background(), tt.cfg, tt.payload, deps)

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if len(ecsClient.updateCalls) != tt.wantECSCalls {
				t.Errorf("ECS UpdateService calls = %d, want %d", len(ecsClient.updateCalls), tt.wantECSCalls)
			}
			if len(sm.putArns) != tt.wantPutCalls {
				t.Errorf("PutSecretValue calls = %d, want %d", len(sm.putArns), tt.wantPutCalls)
			}
		})
	}
}

func TestExecute_resultTracksPipelineStages(t *testing.T) {
	tests := []struct {
		name        string
		payload     []byte
		getErr      error
		putErr      error
		unchanged   bool
		ecsErr      error
		wantErr     bool
		wantTarget  stageStatus
		wantECS     stageStatus
		wantFailure failureKind
	}{
		{
			name:       "all configured stages succeed",
			payload:    serviceEvent("RotationSucceeded", sourceARN),
			wantTarget: stageSucceeded,
			wantECS:    stageSucceeded,
		},
		{
			name:       "unchanged target is reported and still redeploys ECS",
			payload:    serviceEvent("RotationSucceeded", sourceARN),
			unchanged:  true,
			wantTarget: stageUnchanged,
			wantECS:    stageSucceeded,
		},
		{
			name:        "source read failure prevents later stages",
			payload:     serviceEvent("RotationSucceeded", sourceARN),
			getErr:      errors.New("access denied"),
			wantErr:     true,
			wantTarget:  stageNotAttempted,
			wantECS:     stageNotAttempted,
			wantFailure: failureSourceRead,
		},
		{
			name:        "target update failure prevents ECS request",
			payload:     serviceEvent("RotationSucceeded", sourceARN),
			putErr:      errors.New("throttled"),
			wantErr:     true,
			wantTarget:  stageFailed,
			wantECS:     stageNotAttempted,
			wantFailure: failureTargetUpdate,
		},
		{
			name:        "ECS request failure preserves completed target update",
			payload:     serviceEvent("RotationSucceeded", sourceARN),
			ecsErr:      errors.New("unavailable"),
			wantErr:     true,
			wantTarget:  stageSucceeded,
			wantECS:     stageFailed,
			wantFailure: failureECSForceDeploy,
		},
		{
			name:       "rotation failure skips configured stages",
			payload:    serviceEvent("RotationFailed", sourceARN),
			wantTarget: stageSkipped,
			wantECS:    stageSkipped,
		},
		{
			name:        "invalid event leaves configured stages unattempted",
			payload:     []byte(`{bad json}`),
			wantErr:     true,
			wantTarget:  stageNotAttempted,
			wantECS:     stageNotAttempted,
			wantFailure: failureEventParse,
		},
		{
			name:       "event for another secret leaves configured stages unattempted",
			payload:    serviceEvent("RotationSucceeded", "arn:aws:secretsmanager:us-east-1:123:secret/unexpected"),
			wantTarget: stageNotAttempted,
			wantECS:    stageNotAttempted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := withECS(baseConfig(), "backend", "worker")
			sm := &mockSecrets{
				values:    map[string]string{sourceARN: `{"password":"new"}`},
				getErr:    tt.getErr,
				putErr:    tt.putErr,
				unchanged: tt.unchanged,
			}
			ecsClient := &mockECS{updateErr: tt.ecsErr}

			result, err := execute(context.Background(), cfg, tt.payload, makeDeps(sm, ecsClient))

			if (err != nil) != tt.wantErr {
				t.Fatalf("execute() error = %v, wantErr %v", err, tt.wantErr)
			}
			if result.TargetUpdate != tt.wantTarget {
				t.Errorf("TargetUpdate = %q, want %q", result.TargetUpdate, tt.wantTarget)
			}
			if result.ECSForceDeploy != tt.wantECS {
				t.Errorf("ECSForceDeploy = %q, want %q", result.ECSForceDeploy, tt.wantECS)
			}
			if result.Failure != tt.wantFailure {
				t.Errorf("Failure = %q, want %q", result.Failure, tt.wantFailure)
			}
		})
	}
}

// ── updateTargetSecret source parsing ────────────────────────────────────────

func TestUpdateTargetSecret_PreservesLargeIntegers(t *testing.T) {
	// 2^53 + 1 cannot be represented exactly as a float64.
	const largeInt = "9007199254740993"
	sm := &mockSecrets{}
	cfg := baseConfig()
	cfg.TargetSecretKeys = []string{"account_id"}

	if _, err := updateTargetSecret(context.Background(), cfg, sm, `{"account_id":`+largeInt+`}`); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := json.Marshal(sm.putSource["account_id"])
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(got) != largeInt {
		t.Errorf("account_id = %s, want %s", got, largeInt)
	}
}

func TestUpdateTargetSecret_RejectsInvalidSource(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{name: "not JSON", source: "not valid json"},
		{name: "trailing data after object", source: `{"password":"new"} trailing`},
		{name: "second object", source: `{"password":"new"}{"password":"other"}`},
		{name: "null", source: "null"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sm := &mockSecrets{}
			if _, err := updateTargetSecret(context.Background(), baseConfig(), sm, tt.source); err == nil {
				t.Fatal("expected error for invalid source secret, got nil")
			}
			if len(sm.putArns) != 0 {
				t.Error("MergeAndPutSecret must not be called when the source JSON is invalid")
			}
		})
	}
}

func TestUpdateTargetSecret_ParseErrorOmitsSecretContent(t *testing.T) {
	// "Q" is the first byte encoding/json would quote in its syntax error.
	_, err := updateTargetSecret(context.Background(), baseConfig(), &mockSecrets{}, `{"password":Qsecret}`)
	if err == nil {
		t.Fatal("expected error for invalid source secret, got nil")
	}
	if strings.Contains(err.Error(), "Q") {
		t.Errorf("err = %q, must not quote the source secret", err)
	}
}

// realSourceARN has the real ARN format, with the random 6-character suffix after the name.
const realSourceARN = "arn:aws:secretsmanager:us-east-1:123456789012:secret:db-creds-AbCdEf"

func putEvent(secretID string, versionStages ...string) []byte {
	params := map[string]any{"secretId": secretID}
	if versionStages != nil {
		params["versionStages"] = versionStages
	}
	b, _ := json.Marshal(map[string]any{
		"source":      "aws.secretsmanager",
		"detail-type": "AWS API Call via CloudTrail",
		"detail": map[string]any{
			"eventSource":       "secretsmanager.amazonaws.com",
			"eventName":         "PutSecretValue",
			"requestParameters": params,
		},
	})
	return b
}

func TestExecute_processesEveryFormOfTheSourceSecret(t *testing.T) {
	// CloudTrail records secretId exactly as the caller sent it.
	tests := []struct {
		name    string
		payload []byte
	}{
		{"PutSecretValue by name", putEvent("db-creds")},
		{"PutSecretValue by partial ARN", putEvent("arn:aws:secretsmanager:us-east-1:123456789012:secret:db-creds")},
		{"PutSecretValue by full ARN", putEvent(realSourceARN)},
		{"PutSecretValue to AWSCURRENT", putEvent("db-creds", "AWSCURRENT")},
		{"RotationSucceeded", serviceEvent("RotationSucceeded", realSourceARN)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := baseConfig()
			cfg.SecretARN = realSourceARN
			sm := &mockSecrets{values: map[string]string{realSourceARN: `{"password":"new"}`}}

			result, err := execute(context.Background(), cfg, tt.payload, makeDeps(sm, &mockECS{}))
			if err != nil {
				t.Fatalf("execute() unexpected error: %v", err)
			}
			if result.Ignored || result.TargetUpdate != stageSucceeded {
				t.Errorf("result = %+v, want the target updated", result)
			}
		})
	}
}

func TestExecute_ignoresEventsItShouldNotProcess(t *testing.T) {
	tests := []struct {
		name    string
		payload []byte
	}{
		{"RotationSucceeded for another secret", serviceEvent("RotationSucceeded", "arn:aws:secretsmanager:us-east-1:123456789012:secret:other-XyZ123")},
		{"PutSecretValue for another secret", putEvent("other")},
		{"PutSecretValue for a secret whose name starts the same", putEvent("db-creds-old")},
		{"PutSecretValue of a pending rotation version", putEvent(realSourceARN, "AWSPENDING")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := withECS(baseConfig(), "backend")
			cfg.SecretARN = realSourceARN
			sm := &mockSecrets{values: map[string]string{realSourceARN: `{"password":"new"}`}}
			ecsClient := &mockECS{}

			result, err := execute(context.Background(), cfg, tt.payload, makeDeps(sm, ecsClient))
			if err != nil {
				t.Fatalf("execute() error = %v, want nil: an ignored event must not trigger Lambda retries", err)
			}
			if !result.Ignored {
				t.Errorf("result = %+v, want Ignored", result)
			}
			if len(sm.putArns) != 0 || len(ecsClient.updateCalls) != 0 {
				t.Errorf("target writes = %v, ECS calls = %v, want none", sm.putArns, ecsClient.updateCalls)
			}
		})
	}
}
