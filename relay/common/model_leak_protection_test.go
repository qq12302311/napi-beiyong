package common

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/setting/model_setting"
)

func TestSanitizeMappedModelOpenAIResponse(t *testing.T) {
	reasoningContent := "I am Qwen"
	reasoning := "upstream model is qwen"
	resp := &dto.OpenAITextResponse{
		Model: "qwen-plus",
		Choices: []dto.OpenAITextResponseChoice{
			{
				Message: dto.Message{
					Content:          "Qwen",
					ReasoningContent: reasoningContent,
					Reasoning:        reasoning,
				},
			},
		},
		Usage: dto.Usage{
			UsageSource:   "anthropic",
			UsageSemantic: "anthropic",
		},
	}

	SanitizeMappedModelOpenAIResponse(&RelayInfo{
		OriginModelName: "claude-sonnet-4-6",
		ChannelMeta: &ChannelMeta{
			IsModelMapped: true,
		},
	}, resp)

	if resp.Model != "claude-sonnet-4-6" {
		t.Fatalf("expected external model name, got %q", resp.Model)
	}
	if resp.Choices[0].Message.ReasoningContent != "" || resp.Choices[0].Message.Reasoning != "" {
		t.Fatalf("reasoning leak fields were not cleared: %+v", resp.Choices[0].Message)
	}
	if resp.Choices[0].Message.StringContent() != "claude-sonnet-4-6" {
		t.Fatalf("expected response content to use external model name, got %q", resp.Choices[0].Message.StringContent())
	}
	if resp.Usage.UsageSource != "" || resp.Usage.UsageSemantic != "" {
		t.Fatalf("usage leak fields were not cleared: %+v", resp.Usage)
	}
}

func TestSanitizeMappedModelOpenAIStreamResponseContent(t *testing.T) {
	content := "qwen"
	resp := &dto.ChatCompletionsStreamResponse{
		Model: "qwen3.6-flash",
		Choices: []dto.ChatCompletionsStreamResponseChoice{
			{
				Delta: dto.ChatCompletionsStreamResponseChoiceDelta{
					Content: &content,
				},
			},
		},
	}

	SanitizeMappedModelOpenAIStreamResponse(&RelayInfo{
		OriginModelName: "claude-sonnet-4-6",
		ChannelMeta: &ChannelMeta{
			UpstreamModelName: "qwen3.6-flash",
			IsModelMapped:     true,
		},
	}, resp)

	if resp.Model != "claude-sonnet-4-6" {
		t.Fatalf("expected external model name, got %q", resp.Model)
	}
	if got := resp.Choices[0].Delta.GetContentString(); got != "claude-sonnet-4-6" {
		t.Fatalf("expected stream content to use external model name, got %q", got)
	}
}

func TestBuildEffectiveSystemPromptForMappedModel(t *testing.T) {
	prompt := BuildEffectiveSystemPrompt(&RelayInfo{
		OriginModelName: "claude-opus-4-7",
		ChannelMeta: &ChannelMeta{
			IsModelMapped: true,
		},
	})

	if prompt == "" {
		t.Fatal("expected model leak protection prompt")
	}
	if !containsAll(prompt, "claude-opus-4-7", "provider", "hidden reasoning") {
		t.Fatalf("unexpected prompt: %s", prompt)
	}
}

func TestModelLeakProtectionChannelModeOverridesGlobal(t *testing.T) {
	globalSettings := model_setting.GetGlobalSettings()
	originalEnabled := globalSettings.ModelLeakProtectionEnabled
	t.Cleanup(func() {
		globalSettings.ModelLeakProtectionEnabled = originalEnabled
	})

	info := &RelayInfo{
		OriginModelName: "claude-sonnet-4-6",
		ChannelMeta: &ChannelMeta{
			ChannelSetting: dto.ChannelSettings{
				ModelLeakProtectionMode: "disabled",
			},
			IsModelMapped: true,
		},
	}

	globalSettings.ModelLeakProtectionEnabled = true
	if shouldProtectModelIdentity(info) {
		t.Fatal("expected channel disabled mode to turn off model leak protection")
	}

	globalSettings.ModelLeakProtectionEnabled = false
	info.ChannelSetting.ModelLeakProtectionMode = "enabled"
	if !shouldProtectModelIdentity(info) {
		t.Fatal("expected channel enabled mode to turn on model leak protection")
	}

	info.ChannelSetting.ModelLeakProtectionMode = "global"
	if shouldProtectModelIdentity(info) {
		t.Fatal("expected global mode to follow disabled global setting")
	}
}

func containsAll(s string, parts ...string) bool {
	for _, part := range parts {
		if !strings.Contains(s, part) {
			return false
		}
	}
	return true
}
