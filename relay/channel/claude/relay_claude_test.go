package claude

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

func TestRequestOpenAI2ClaudeMessagePreservesThinkingBlocks(t *testing.T) {
	request := dto.GeneralOpenAIRequest{
		Model:     "claude-sonnet-4-20250514-thinking",
		MaxTokens: common.GetPointer[uint](2048),
		Messages: []dto.Message{
			{
				Role: "user",
				Content: []any{
					map[string]any{
						"type": "text",
						"text": "use a tool",
					},
				},
			},
			{
				Role: "assistant",
				Content: []any{
					map[string]any{
						"type":      "thinking",
						"thinking":  "private reasoning",
						"signature": "sig_123",
					},
					map[string]any{
						"type": "redacted_thinking",
						"data": "encrypted_456",
					},
					map[string]any{
						"type": "text",
						"text": "I should call a tool.",
					},
				},
			},
		},
	}

	claudeRequest, err := RequestOpenAI2ClaudeMessage(nil, request)
	if err != nil {
		t.Fatalf("RequestOpenAI2ClaudeMessage returned error: %v", err)
	}
	if len(claudeRequest.Messages) != 2 {
		t.Fatalf("message count = %d, want 2", len(claudeRequest.Messages))
	}

	content, ok := claudeRequest.Messages[1].Content.([]dto.ClaudeMediaMessage)
	if !ok {
		t.Fatalf("assistant content type = %T, want []dto.ClaudeMediaMessage", claudeRequest.Messages[1].Content)
	}
	if len(content) != 3 {
		t.Fatalf("assistant content block count = %d, want 3", len(content))
	}
	if content[0].Type != "thinking" || content[0].Thinking == nil || *content[0].Thinking != "private reasoning" || content[0].Signature != "sig_123" {
		raw, _ := json.Marshal(content[0])
		t.Fatalf("thinking block was not preserved: %s", raw)
	}
	if content[1].Type != "redacted_thinking" || content[1].Data != "encrypted_456" {
		raw, _ := json.Marshal(content[1])
		t.Fatalf("redacted_thinking block was not preserved: %s", raw)
	}
	if content[2].Type != "text" || content[2].Text == nil || *content[2].Text != "I should call a tool." {
		raw, _ := json.Marshal(content[2])
		t.Fatalf("text block was not preserved: %s", raw)
	}
}

func TestNormalizeClaudeNativeContentBlockPreservesThinkingBlocks(t *testing.T) {
	thinkingIndex := 0
	textIndex := 1
	claudeInfo := &ClaudeResponseInfo{}

	thinkingStart := &dto.ClaudeResponse{
		Type:  "content_block_start",
		Index: &thinkingIndex,
		ContentBlock: &dto.ClaudeMediaMessage{
			Type: "thinking",
		},
	}
	if !normalizeClaudeNativeContentBlock(claudeInfo, thinkingStart) {
		t.Fatal("thinking content_block_start should be forwarded")
	}
	if thinkingStart.Index == nil || *thinkingStart.Index != 0 {
		t.Fatalf("thinking block index = %v, want 0", thinkingStart.Index)
	}

	thinkingDelta := &dto.ClaudeResponse{
		Type:  "content_block_delta",
		Index: &thinkingIndex,
		Delta: &dto.ClaudeMediaMessage{
			Type:     "thinking_delta",
			Thinking: common.GetPointer("private reasoning"),
		},
	}
	if !normalizeClaudeNativeContentBlock(claudeInfo, thinkingDelta) {
		t.Fatal("thinking_delta should be forwarded")
	}
	if thinkingDelta.Index == nil || *thinkingDelta.Index != 0 {
		t.Fatalf("thinking delta index = %v, want 0", thinkingDelta.Index)
	}

	signatureDelta := &dto.ClaudeResponse{
		Type:  "content_block_delta",
		Index: &thinkingIndex,
		Delta: &dto.ClaudeMediaMessage{
			Type:      "signature_delta",
			Signature: "sig_123",
		},
	}
	if !normalizeClaudeNativeContentBlock(claudeInfo, signatureDelta) {
		t.Fatal("signature_delta should be forwarded")
	}
	if signatureDelta.Index == nil || *signatureDelta.Index != 0 {
		t.Fatalf("signature delta index = %v, want 0", signatureDelta.Index)
	}

	textStart := &dto.ClaudeResponse{
		Type:  "content_block_start",
		Index: &textIndex,
		ContentBlock: &dto.ClaudeMediaMessage{
			Type: "text",
		},
	}
	if !normalizeClaudeNativeContentBlock(claudeInfo, textStart) {
		t.Fatal("text content_block_start should be forwarded")
	}
	if textStart.Index == nil || *textStart.Index != 1 {
		t.Fatalf("text block index = %v, want 1", textStart.Index)
	}
}

func TestSanitizeMappedModelClaudeResponsePreservesThinkingContent(t *testing.T) {
	thinking := "private reasoning"
	response := &dto.ClaudeResponse{
		Model: "deepseek-v4-flash",
		Content: []dto.ClaudeMediaMessage{
			{
				Type:      "thinking",
				Thinking:  &thinking,
				Signature: "sig_123",
			},
		},
	}
	info := &relaycommon.RelayInfo{
		OriginModelName: "claude-sonnet-4-6",
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "deepseek-v4-flash",
			IsModelMapped:     true,
		},
	}

	relaycommon.SanitizeMappedModelClaudeResponse(info, response)

	if len(response.Content) != 1 {
		t.Fatalf("content block count = %d, want 1", len(response.Content))
	}
	if response.Content[0].Type != "thinking" || response.Content[0].Thinking == nil || *response.Content[0].Thinking != thinking || response.Content[0].Signature != "sig_123" {
		raw, _ := json.Marshal(response.Content[0])
		t.Fatalf("thinking block was not preserved after sanitize: %s", raw)
	}
}

func TestFormatClaudeResponseInfo_MessageStart(t *testing.T) {
	claudeInfo := &ClaudeResponseInfo{
		Usage: &dto.Usage{},
	}
	claudeResponse := &dto.ClaudeResponse{
		Type: "message_start",
		Message: &dto.ClaudeMediaMessage{
			Id:    "msg_123",
			Model: "claude-3-5-sonnet",
			Usage: &dto.ClaudeUsage{
				InputTokens:              100,
				OutputTokens:             1,
				CacheCreationInputTokens: 50,
				CacheReadInputTokens:     30,
			},
		},
	}

	ok := FormatClaudeResponseInfo(claudeResponse, nil, claudeInfo)
	if !ok {
		t.Fatal("expected true")
	}
	if claudeInfo.Usage.PromptTokens != 100 {
		t.Errorf("PromptTokens = %d, want 100", claudeInfo.Usage.PromptTokens)
	}
	if claudeInfo.Usage.PromptTokensDetails.CachedTokens != 30 {
		t.Errorf("CachedTokens = %d, want 30", claudeInfo.Usage.PromptTokensDetails.CachedTokens)
	}
	if claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens != 50 {
		t.Errorf("CachedCreationTokens = %d, want 50", claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens)
	}
	if claudeInfo.ResponseId != "msg_123" {
		t.Errorf("ResponseId = %s, want msg_123", claudeInfo.ResponseId)
	}
	if claudeInfo.Model != "claude-3-5-sonnet" {
		t.Errorf("Model = %s, want claude-3-5-sonnet", claudeInfo.Model)
	}
}

func TestFormatClaudeResponseInfo_MessageDelta_FullUsage(t *testing.T) {
	// message_start 先积累 usage
	claudeInfo := &ClaudeResponseInfo{
		Usage: &dto.Usage{
			PromptTokens: 100,
			PromptTokensDetails: dto.InputTokenDetails{
				CachedTokens:         30,
				CachedCreationTokens: 50,
			},
			CompletionTokens: 1,
		},
	}

	// message_delta 带完整 usage（原生 Anthropic 场景）
	claudeResponse := &dto.ClaudeResponse{
		Type: "message_delta",
		Usage: &dto.ClaudeUsage{
			InputTokens:              100,
			OutputTokens:             200,
			CacheCreationInputTokens: 50,
			CacheReadInputTokens:     30,
		},
	}

	ok := FormatClaudeResponseInfo(claudeResponse, nil, claudeInfo)
	if !ok {
		t.Fatal("expected true")
	}
	if claudeInfo.Usage.PromptTokens != 100 {
		t.Errorf("PromptTokens = %d, want 100", claudeInfo.Usage.PromptTokens)
	}
	if claudeInfo.Usage.CompletionTokens != 200 {
		t.Errorf("CompletionTokens = %d, want 200", claudeInfo.Usage.CompletionTokens)
	}
	if claudeInfo.Usage.TotalTokens != 300 {
		t.Errorf("TotalTokens = %d, want 300", claudeInfo.Usage.TotalTokens)
	}
	if !claudeInfo.Done {
		t.Error("expected Done = true")
	}
}

func TestFormatClaudeResponseInfo_MessageDelta_OnlyOutputTokens(t *testing.T) {
	// 模拟 Bedrock: message_start 已积累 usage
	claudeInfo := &ClaudeResponseInfo{
		Usage: &dto.Usage{
			PromptTokens: 100,
			PromptTokensDetails: dto.InputTokenDetails{
				CachedTokens:         30,
				CachedCreationTokens: 50,
			},
			CompletionTokens:            1,
			ClaudeCacheCreation5mTokens: 10,
			ClaudeCacheCreation1hTokens: 20,
		},
	}

	// Bedrock 的 message_delta 只有 output_tokens，缺少 input_tokens 和 cache 字段
	claudeResponse := &dto.ClaudeResponse{
		Type: "message_delta",
		Usage: &dto.ClaudeUsage{
			OutputTokens: 200,
			// InputTokens, CacheCreationInputTokens, CacheReadInputTokens 都是 0
		},
	}

	ok := FormatClaudeResponseInfo(claudeResponse, nil, claudeInfo)
	if !ok {
		t.Fatal("expected true")
	}
	// PromptTokens 应保持 message_start 的值（因为 message_delta 的 InputTokens=0，不更新）
	if claudeInfo.Usage.PromptTokens != 100 {
		t.Errorf("PromptTokens = %d, want 100", claudeInfo.Usage.PromptTokens)
	}
	if claudeInfo.Usage.CompletionTokens != 200 {
		t.Errorf("CompletionTokens = %d, want 200", claudeInfo.Usage.CompletionTokens)
	}
	if claudeInfo.Usage.TotalTokens != 300 {
		t.Errorf("TotalTokens = %d, want 300", claudeInfo.Usage.TotalTokens)
	}
	// cache 字段应保持 message_start 的值
	if claudeInfo.Usage.PromptTokensDetails.CachedTokens != 30 {
		t.Errorf("CachedTokens = %d, want 30", claudeInfo.Usage.PromptTokensDetails.CachedTokens)
	}
	if claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens != 50 {
		t.Errorf("CachedCreationTokens = %d, want 50", claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens)
	}
	if claudeInfo.Usage.ClaudeCacheCreation5mTokens != 10 {
		t.Errorf("ClaudeCacheCreation5mTokens = %d, want 10", claudeInfo.Usage.ClaudeCacheCreation5mTokens)
	}
	if claudeInfo.Usage.ClaudeCacheCreation1hTokens != 20 {
		t.Errorf("ClaudeCacheCreation1hTokens = %d, want 20", claudeInfo.Usage.ClaudeCacheCreation1hTokens)
	}
	if !claudeInfo.Done {
		t.Error("expected Done = true")
	}
}

func TestFormatClaudeResponseInfo_NilClaudeInfo(t *testing.T) {
	claudeResponse := &dto.ClaudeResponse{Type: "message_start"}
	ok := FormatClaudeResponseInfo(claudeResponse, nil, nil)
	if ok {
		t.Error("expected false for nil claudeInfo")
	}
}

func TestFormatClaudeResponseInfo_ContentBlockDelta(t *testing.T) {
	text := "hello"
	claudeInfo := &ClaudeResponseInfo{
		Usage:        &dto.Usage{},
		ResponseText: strings.Builder{},
	}
	claudeResponse := &dto.ClaudeResponse{
		Type: "content_block_delta",
		Delta: &dto.ClaudeMediaMessage{
			Text: &text,
		},
	}

	ok := FormatClaudeResponseInfo(claudeResponse, nil, claudeInfo)
	if !ok {
		t.Fatal("expected true")
	}
	if claudeInfo.ResponseText.String() != "hello" {
		t.Errorf("ResponseText = %q, want %q", claudeInfo.ResponseText.String(), "hello")
	}
}

func TestBuildOpenAIStyleUsageFromClaudeUsage(t *testing.T) {
	usage := &dto.Usage{
		PromptTokens:     100,
		CompletionTokens: 20,
		PromptTokensDetails: dto.InputTokenDetails{
			CachedTokens:         30,
			CachedCreationTokens: 50,
		},
		ClaudeCacheCreation5mTokens: 10,
		ClaudeCacheCreation1hTokens: 20,
		UsageSemantic:               "anthropic",
	}

	openAIUsage := buildOpenAIStyleUsageFromClaudeUsage(usage)

	if openAIUsage.PromptTokens != 180 {
		t.Fatalf("PromptTokens = %d, want 180", openAIUsage.PromptTokens)
	}
	if openAIUsage.InputTokens != 180 {
		t.Fatalf("InputTokens = %d, want 180", openAIUsage.InputTokens)
	}
	if openAIUsage.TotalTokens != 200 {
		t.Fatalf("TotalTokens = %d, want 200", openAIUsage.TotalTokens)
	}
	if openAIUsage.UsageSemantic != "openai" {
		t.Fatalf("UsageSemantic = %s, want openai", openAIUsage.UsageSemantic)
	}
	if openAIUsage.UsageSource != "anthropic" {
		t.Fatalf("UsageSource = %s, want anthropic", openAIUsage.UsageSource)
	}
}

func TestBuildOpenAIStyleUsageFromClaudeUsagePreservesCacheCreationRemainder(t *testing.T) {
	tests := []struct {
		name                    string
		cachedCreationTokens    int
		cacheCreationTokens5m   int
		cacheCreationTokens1h   int
		expectedTotalInputToken int
	}{
		{
			name:                    "prefers aggregate when it includes remainder",
			cachedCreationTokens:    50,
			cacheCreationTokens5m:   10,
			cacheCreationTokens1h:   20,
			expectedTotalInputToken: 180,
		},
		{
			name:                    "falls back to split tokens when aggregate missing",
			cachedCreationTokens:    0,
			cacheCreationTokens5m:   10,
			cacheCreationTokens1h:   20,
			expectedTotalInputToken: 160,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usage := &dto.Usage{
				PromptTokens:     100,
				CompletionTokens: 20,
				PromptTokensDetails: dto.InputTokenDetails{
					CachedTokens:         30,
					CachedCreationTokens: tt.cachedCreationTokens,
				},
				ClaudeCacheCreation5mTokens: tt.cacheCreationTokens5m,
				ClaudeCacheCreation1hTokens: tt.cacheCreationTokens1h,
				UsageSemantic:               "anthropic",
			}

			openAIUsage := buildOpenAIStyleUsageFromClaudeUsage(usage)

			if openAIUsage.PromptTokens != tt.expectedTotalInputToken {
				t.Fatalf("PromptTokens = %d, want %d", openAIUsage.PromptTokens, tt.expectedTotalInputToken)
			}
			if openAIUsage.InputTokens != tt.expectedTotalInputToken {
				t.Fatalf("InputTokens = %d, want %d", openAIUsage.InputTokens, tt.expectedTotalInputToken)
			}
		})
	}
}
