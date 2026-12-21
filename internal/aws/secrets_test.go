package aws

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

type mockSecretsClient struct {
	getOut *secretsmanager.GetSecretValueOutput
	getErr error
	putErr error

	putCalledWith *secretsmanager.PutSecretValueInput
	putCount      int
	// applyPut makes a successful put become the value returned by later gets, as Secrets Manager would.
	applyPut bool
}

func (m *mockSecretsClient) GetSecretValue(_ context.Context, params *secretsmanager.GetSecretValueInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error) {
	return m.getOut, m.getErr
}

func (m *mockSecretsClient) PutSecretValue(_ context.Context, params *secretsmanager.PutSecretValueInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.PutSecretValueOutput, error) {
	m.putCalledWith = params
	m.putCount++
	if m.applyPut && m.putErr == nil {
		m.getOut = &secretsmanager.GetSecretValueOutput{
			SecretString: params.SecretString,
			VersionId:    aws.String(fmt.Sprintf("v%d", m.putCount+1)),
		}
	}
	return &secretsmanager.PutSecretValueOutput{}, m.putErr
}

func secretString(v map[string]any) *secretsmanager.GetSecretValueOutput {
	raw, _ := json.Marshal(v)
	return &secretsmanager.GetSecretValueOutput{SecretString: aws.String(string(raw))}
}

// ── GetSecretString ──────────────────────────────────────────────────────────

func TestGetSecretString(t *testing.T) {
	tests := []struct {
		name    string
		out     *secretsmanager.GetSecretValueOutput
		err     error
		want    string
		wantErr bool
	}{
		{
			name: "returns secret string",
			out:  &secretsmanager.GetSecretValueOutput{SecretString: aws.String(`{"password":"abc"}`)},
			want: `{"password":"abc"}`,
		},
		{
			name:    "aws error propagated",
			err:     errors.New("access denied"),
			wantErr: true,
		},
		{
			name:    "nil secret string",
			out:     &secretsmanager.GetSecretValueOutput{SecretString: nil},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sm := NewSecretsManager(&mockSecretsClient{getOut: tt.out, getErr: tt.err})
			got, err := sm.GetSecretString(context.Background(), "arn:test")
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// ── MergeAndPutSecret ────────────────────────────────────────────────────────

// mergeCase describes one MergeAndPutSecret call. wantPut lists values the
// written secret must contain; wantAbsent lists keys it must not contain.
type mergeCase struct {
	name          string
	target        map[string]any
	source        map[string]any
	keys          []string
	getErr        error
	putErr        error
	wantErr       bool
	wantNoPut     bool
	wantUnchanged bool
	wantPut       map[string]any
	wantAbsent    []string
}

func TestMergeAndPutSecret(t *testing.T) {
	target := map[string]any{
		"host":     "db.example.com",
		"port":     "5432",
		"dbname":   "mydb",
		"username": "app",
		"password": "old",
	}
	source := map[string]any{
		"username": "app",
		"password": "newpass",
	}

	tests := []mergeCase{
		{
			name:    "updates single key",
			target:  target,
			source:  source,
			keys:    []string{"password"},
			wantPut: map[string]any{"password": "newpass", "host": "db.example.com"},
		},
		{
			name:    "updates multiple keys",
			target:  target,
			source:  source,
			keys:    []string{"username", "password"},
			wantPut: map[string]any{"username": "app", "password": "newpass"},
		},
		{
			name:       "maps source key to different target key",
			target:     map[string]any{"MB_DB_PASS": "old"},
			source:     map[string]any{"password": "newpass"},
			keys:       []string{"password:MB_DB_PASS"},
			wantPut:    map[string]any{"MB_DB_PASS": "newpass"},
			wantAbsent: []string{"password"},
		},
		{
			name:          "unchanged values skip PutSecretValue",
			target:        map[string]any{"host": "db.example.com", "password": "newpass"},
			source:        source,
			keys:          []string{"password"},
			wantNoPut:     true,
			wantUnchanged: true,
		},
		{
			name:    "new destination key is written even when other values match",
			target:  map[string]any{"password": "newpass"},
			source:  source,
			keys:    []string{"password", "password:MB_DB_PASS"},
			wantPut: map[string]any{"MB_DB_PASS": "newpass"},
		},
		{
			name:      "missing source key returns error without calling PutSecretValue",
			target:    target,
			source:    source,
			keys:      []string{"missing_key"},
			wantErr:   true,
			wantNoPut: true,
		},
		{
			name:    "get error propagated",
			target:  target,
			source:  source,
			keys:    []string{"password"},
			getErr:  errors.New("access denied"),
			wantErr: true,
		},
		{
			name:    "put error propagated",
			target:  target,
			source:  source,
			keys:    []string{"password"},
			putErr:  errors.New("throttled"),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runMergeCase(t, tt)
		})
	}
}

func runMergeCase(t *testing.T, tt mergeCase) {
	t.Helper()
	mock := &mockSecretsClient{
		getOut: secretString(tt.target),
		getErr: tt.getErr,
		putErr: tt.putErr,
	}
	sm := NewSecretsManager(mock)

	changed, err := sm.MergeAndPutSecret(context.Background(), "arn:target", tt.source, tt.keys)
	if (err != nil) != tt.wantErr {
		t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
	}
	if tt.wantNoPut && mock.putCalledWith != nil {
		t.Error("PutSecretValue must not be called")
	}
	if tt.wantErr {
		return
	}
	if changed == tt.wantUnchanged {
		t.Errorf("changed = %v, want %v", changed, !tt.wantUnchanged)
	}
	if tt.wantPut != nil {
		assertPutSecret(t, mock.putCalledWith, tt.wantPut, tt.wantAbsent)
	}
}

// assertPutSecret checks that PutSecretValue was called with a secret holding want and none of absent.
func assertPutSecret(t *testing.T, input *secretsmanager.PutSecretValueInput, want map[string]any, absent []string) {
	t.Helper()
	if input == nil {
		t.Fatal("PutSecretValue was not called")
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(*input.SecretString), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	for _, k := range absent {
		if _, ok := got[k]; ok {
			t.Errorf("key %q should not appear in target", k)
		}
	}
}

func TestMergeAndPutSecret_InvalidTargetJSON(t *testing.T) {
	mock := &mockSecretsClient{
		getOut: &secretsmanager.GetSecretValueOutput{
			SecretString: aws.String("not valid json"),
			VersionId:    aws.String("v1"),
		},
	}
	sm := NewSecretsManager(mock)
	_, err := sm.MergeAndPutSecret(context.Background(), "arn:target", map[string]any{"password": "new"}, []string{"password"})
	if err == nil {
		t.Fatal("expected error for non-JSON target secret, got nil")
	}
	if mock.putCalledWith != nil {
		t.Error("PutSecretValue must not be called when target JSON is invalid")
	}
}

// ── MergeAndPutSecret idempotency ────────────────────────────────────────────

func TestMergeAndPutSecret_ClientRequestToken(t *testing.T) {
	const versionID = "abc-123-version"
	raw, _ := json.Marshal(map[string]any{"password": "old"})
	getOut := &secretsmanager.GetSecretValueOutput{
		SecretString: aws.String(string(raw)),
		VersionId:    aws.String(versionID),
	}

	mock := &mockSecretsClient{getOut: getOut}
	sm := NewSecretsManager(mock)

	if _, err := sm.MergeAndPutSecret(context.Background(), "arn:target", map[string]any{"password": "new"}, []string{"password"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if mock.putCalledWith == nil {
		t.Fatal("PutSecretValue was not called")
	}

	got := aws.ToString(mock.putCalledWith.ClientRequestToken)
	want := idempotencyToken("arn:target", versionID)
	if got != want {
		t.Errorf("ClientRequestToken = %q, want %q", got, want)
	}
}

func TestMergeAndPutSecret_SequentialRetry(t *testing.T) {
	mock := &mockSecretsClient{
		getOut: &secretsmanager.GetSecretValueOutput{
			SecretString: aws.String(`{"host":"db.example.com","password":"old"}`),
			VersionId:    aws.String("v1"),
		},
		applyPut: true,
	}
	sm := NewSecretsManager(mock)
	source := map[string]any{"password": "new"}

	for attempt := 1; attempt <= 3; attempt++ {
		changed, err := sm.MergeAndPutSecret(context.Background(), "arn:target", source, []string{"password"})
		if err != nil {
			t.Fatalf("attempt %d: unexpected error: %v", attempt, err)
		}
		if want := attempt == 1; changed != want {
			t.Errorf("attempt %d: changed = %v, want %v", attempt, changed, want)
		}
	}

	if mock.putCount != 1 {
		t.Errorf("PutSecretValue called %d times, want 1", mock.putCount)
	}
}

func TestIdempotencyToken(t *testing.T) {
	a := idempotencyToken("arn:aws:secretsmanager:us-east-1:123:secret/prod", "v1")
	b := idempotencyToken("arn:aws:secretsmanager:us-east-1:123:secret/prod", "v1")
	c := idempotencyToken("arn:aws:secretsmanager:us-east-1:123:secret/prod", "v2")

	if a != b {
		t.Error("same inputs must produce same token")
	}
	if a == c {
		t.Error("different versionID must produce different token")
	}
	// UUID format: 8-4-4-4-12
	if len(a) != 36 {
		t.Errorf("token length = %d, want 36", len(a))
	}
}

// ── MergeAndPutSecret number precision ───────────────────────────────────────

func TestMergeAndPutSecret_PreservesLargeIntegers(t *testing.T) {
	// 2^53 + 1 and 2^53 + 3 cannot be represented exactly as float64.
	mock := &mockSecretsClient{
		getOut: &secretsmanager.GetSecretValueOutput{
			SecretString: aws.String(`{"user_id":9007199254740995,"account_id":1}`),
			VersionId:    aws.String("v1"),
		},
	}
	sm := NewSecretsManager(mock)
	source := map[string]any{"account_id": json.Number("9007199254740993")}

	changed, err := sm.MergeAndPutSecret(context.Background(), "arn:target", source, []string{"account_id"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !changed || mock.putCalledWith == nil {
		t.Fatal("PutSecretValue was not called")
	}

	want := `{"account_id":9007199254740993,"user_id":9007199254740995}`
	if got := aws.ToString(mock.putCalledWith.SecretString); got != want {
		t.Errorf("SecretString = %s, want %s", got, want)
	}
}

func TestMergeAndPutSecret_UnchangedLargeInteger(t *testing.T) {
	mock := &mockSecretsClient{
		getOut: &secretsmanager.GetSecretValueOutput{
			SecretString: aws.String(`{"account_id":9007199254740993}`),
			VersionId:    aws.String("v1"),
		},
	}
	sm := NewSecretsManager(mock)
	source := map[string]any{"account_id": json.Number("9007199254740993")}

	changed, err := sm.MergeAndPutSecret(context.Background(), "arn:target", source, []string{"account_id"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if changed || mock.putCalledWith != nil {
		t.Error("PutSecretValue must not be called when the large integer is unchanged")
	}
}

func TestMergeAndPutSecret_TrailingDataInTarget(t *testing.T) {
	mock := &mockSecretsClient{
		getOut: &secretsmanager.GetSecretValueOutput{
			SecretString: aws.String(`{"password":"old"} trailing`),
			VersionId:    aws.String("v1"),
		},
	}
	sm := NewSecretsManager(mock)
	if _, err := sm.MergeAndPutSecret(context.Background(), "arn:target", map[string]any{"password": "new"}, []string{"password"}); err == nil {
		t.Fatal("expected error for trailing data in target secret, got nil")
	}
	if mock.putCalledWith != nil {
		t.Error("PutSecretValue must not be called when target JSON is invalid")
	}
}

func TestMergeAndPutSecret_NullTarget(t *testing.T) {
	mock := &mockSecretsClient{
		getOut: &secretsmanager.GetSecretValueOutput{
			SecretString: aws.String("null"),
			VersionId:    aws.String("v1"),
		},
	}
	sm := NewSecretsManager(mock)
	_, err := sm.MergeAndPutSecret(context.Background(), "arn:target", map[string]any{"password": "new"}, []string{"password"})
	if err == nil || !strings.Contains(err.Error(), "not a JSON object") {
		t.Fatalf("err = %v, want a \"not a JSON object\" error", err)
	}
	if mock.putCalledWith != nil {
		t.Error("PutSecretValue must not be called when the target is null")
	}
}

func TestMergeAndPutSecret_ParseErrorOmitsSecretContent(t *testing.T) {
	// "Q" is the first byte encoding/json would quote in its syntax error.
	mock := &mockSecretsClient{
		getOut: &secretsmanager.GetSecretValueOutput{
			SecretString: aws.String(`{"password":Qsecret}`),
			VersionId:    aws.String("v1"),
		},
	}
	_, err := NewSecretsManager(mock).MergeAndPutSecret(context.Background(), "arn:target", map[string]any{"password": "new"}, []string{"password"})
	if err == nil {
		t.Fatal("expected error for invalid target secret, got nil")
	}
	if strings.Contains(err.Error(), "Q") {
		t.Errorf("err = %q, must not quote the target secret", err)
	}
}
