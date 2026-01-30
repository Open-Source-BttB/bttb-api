package core

type GenerateOptions struct {
	// The Messages in a given generation request
	Messages []*Message

	// The Tools available to an LLM
	Tools []*Tool

	// Controls generation randomness (0.0-1.0)
	Temperature *float64

	// Maximum tokens to generate
	MaxOutputTokens *int64

	// Reasoning effort
	ReasoningEffort *string
	// Nucleus sampling parameter
	TopP *float64

	// Gemini thinking options
	Thinking       *bool
	ThinkingBudget *int64
	ThinkingLevel  *string

	// Sequences that will stop generation
	StopSequences []string
}
