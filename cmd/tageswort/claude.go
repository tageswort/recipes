package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// The local model writes the intentions wherever it does so well. In these languages it made
// mistakes of meaning, mixed in another language, or wrote nonsense, so the hosted model that
// also checks every draft writes them.
var claudeLanguages = []string{"de", "es", "fil", "fr", "it", "nl", "pt"}

// completeClaude asks for JSON in the given schema. Counts and lengths aren't part of
// the schemas the service accepts, so the prompt states them and the caller checks them.
func completeClaude(ctx context.Context, prompt string, modelInput any, schema map[string]any, result any) error {
	input, err := json.Marshal(modelInput)
	if err != nil {
		return fmt.Errorf("encode model input: %w", err)
	}
	client := anthropic.NewClient()
	response, err := client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.ModelClaudeHaiku5_5,
		MaxTokens: 16000,
		System:    []anthropic.TextBlockParam{{Text: prompt}},
		Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(string(input)))},
		OutputConfig: anthropic.OutputConfigParam{
			Effort: anthropic.OutputConfigEffortMedium,
			Format: anthropic.JSONOutputFormatParam{Schema: withoutLimits(schema).(map[string]any)},
		},
	})
	if err != nil {
		return fmt.Errorf("Claude: %w", err)
	}
	if response.StopReason != anthropic.StopReasonEndTurn {
		return fmt.Errorf("Claude stopped early: %s", response.StopReason)
	}
	var text strings.Builder
	for _, block := range response.Content {
		if block, ok := block.AsAny().(anthropic.TextBlock); ok {
			text.WriteString(block.Text)
		}
	}
	if err := json.Unmarshal([]byte(text.String()), result); err != nil {
		return fmt.Errorf("Claude did not return the requested JSON object")
	}
	return nil
}

// withoutLimits copies a schema without the keywords for counts and lengths.
func withoutLimits(value any) any {
	schema, ok := value.(map[string]any)
	if !ok {
		return value
	}
	result := make(map[string]any, len(schema))
	for key, child := range schema {
		switch key {
		case "minItems", "maxItems", "maxLength":
		default:
			result[key] = withoutLimits(child)
		}
	}
	return result
}
