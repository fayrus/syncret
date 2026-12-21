package secretjson

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDecodeObject(t *testing.T) {
	got, err := DecodeObject(`{"password":"p","port":12345678901234567890}`)
	if err != nil {
		t.Fatalf("DecodeObject() unexpected error: %v", err)
	}
	if got["password"] != "p" {
		t.Errorf("password = %v, want p", got["password"])
	}
	if got["port"] != json.Number("12345678901234567890") {
		t.Errorf("port = %#v, want the original number text", got["port"])
	}
}

func TestDecodeObject_errors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"syntax error", `{"password":Qsecret}`, "invalid JSON at byte offset 13"},
		{"bad escape in string", `{"password":"a\Qb"}`, "invalid JSON at byte offset 16"},
		{"array", `["Qsecret"]`, "not a JSON object"},
		{"string", `"Qsecret"`, "not a JSON object"},
		{"null", "null", "not a JSON object"},
		{"empty", "", "empty value"},
		{"truncated", `{"password":"Qsec`, "truncated JSON"},
		{"trailing data", `{"password":"p"} Qsecret`, "unexpected data after JSON object"},
		{"second object", `{"password":"p"}{"password":"Q"}`, "unexpected data after JSON object"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := DecodeObject(tt.input)
			if err == nil {
				t.Fatal("DecodeObject() error = nil, want an error")
			}
			if err.Error() != tt.want {
				t.Errorf("DecodeObject() error = %q, want %q", err, tt.want)
			}
			if strings.Contains(err.Error(), "Q") {
				t.Errorf("DecodeObject() error = %q, must not quote the input", err)
			}
		})
	}
}
