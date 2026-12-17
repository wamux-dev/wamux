package aiagent_service

import (
	"strings"
	"testing"

	aiagent_model "github.com/wamux-dev/wamux/pkg/aiagent/model"
)

func TestFlowiseEndpoint(t *testing.T) {
	cases := []struct{ base, id, want string }{
		{"https://flow.example.com", "cf-1", "https://flow.example.com/api/v1/prediction/cf-1"},
		{"https://flow.example.com/", "cf 1", "https://flow.example.com/api/v1/prediction/cf%201"},
		{"https://flow.example.com/api/v1", "cf-1", "https://flow.example.com/api/v1/prediction/cf-1"},
		{"https://flow.example.com/api/v1/prediction/cf-x", "ignored", "https://flow.example.com/api/v1/prediction/cf-x"},
	}
	for _, tc := range cases {
		if got := flowiseEndpoint(tc.base, tc.id); got != tc.want {
			t.Errorf("flowiseEndpoint(%q,%q) = %q, want %q", tc.base, tc.id, got, tc.want)
		}
	}
}

func TestValidateFlowiseConfig(t *testing.T) {
	cfg := &aiagent_model.AIConfig{Provider: aiagent_model.ProviderFlowise, BaseURL: "https://flow.example.com", Model: ""}
	if err := validateAIConfig(cfg, false); err == nil || !strings.Contains(err.Error(), "chatflow") {
		t.Fatalf("missing chatflow id err = %v", err)
	}
	cfg.Model = "cf-1"
	if err := validateAIConfig(cfg, false); err != nil {
		t.Fatalf("valid flowise config rejected: %v", err)
	}
	// Full prediction URL needs no chatflow id and no API key.
	cfg2 := &aiagent_model.AIConfig{Provider: aiagent_model.ProviderFlowise, BaseURL: "https://flow.example.com/api/v1/prediction/cf-x"}
	if err := validateAIConfig(cfg2, false); err != nil {
		t.Fatalf("prediction URL rejected: %v", err)
	}
}
