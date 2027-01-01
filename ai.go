package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type GeminiPart struct {
	Text string `json:"text"`
}

type GeminiContent struct {
	Role  string       `json:"role"` // "user" or "model"
	Parts []GeminiPart `json:"parts"`
}

type GeminiSystemInstruction struct {
	Parts []GeminiPart `json:"parts"`
}

type GeminiRequest struct {
	Contents          []GeminiContent          `json:"contents"`
	SystemInstruction *GeminiSystemInstruction `json:"systemInstruction,omitempty"`
	GenerationConfig  map[string]interface{}   `json:"generationConfig,omitempty"`
}

type GeminiCandidate struct {
	Content GeminiContent `json:"content"`
}

type GeminiResponse struct {
	Candidates []GeminiCandidate `json:"candidates"`
	Error      *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type Conversation struct {
	History []GeminiContent
	// MemoryContext is the per-caller memory block appended to the
	// system prompt so the assistant remembers previous calls.
	MemoryContext string
}

func NewConversation() *Conversation {
	return &Conversation{
		History: make([]GeminiContent, 0),
	}
}

// Chat sends prompt to Gemini AI model and returns response text
func (c *Conversation) Chat(userPrompt string) (string, error) {
	apiKey := AppConfig.GeminiAPI
	if apiKey == "" {
		return "", fmt.Errorf("GEMINI_API key is not configured")
	}

	// Build the request from history + this prompt without mutating
	// history yet, so a failed call does not leave a dangling user turn
	// that gets resent (duplicated) on the next round.
	contents := make([]GeminiContent, 0, len(c.History)+1)
	contents = append(contents, c.History...)
	contents = append(contents, GeminiContent{
		Role:  "user",
		Parts: []GeminiPart{{Text: userPrompt}},
	})

	sysPrompt := AppConfig.SystemPrompt
	if sysPrompt == "" {
		sysPrompt = DefaultSystemPrompt
	}
	sysPrompt += c.MemoryContext

	reply, err := geminiGenerate(contents, sysPrompt, 100)
	if err != nil {
		return "", err
	}

	// Commit both turns only after a successful response, and keep
	// history bounded so long calls do not grow the prompt forever.
	c.History = append(contents, GeminiContent{
		Role:  "model",
		Parts: []GeminiPart{{Text: reply}},
	})
	const maxHistoryTurns = 20
	if len(c.History) > maxHistoryTurns {
		c.History = c.History[len(c.History)-maxHistoryTurns:]
	}

	return reply, nil
}

// geminiGenerate sends one generateContent request with model fallback
// and returns the reply text.
func geminiGenerate(contents []GeminiContent, sysPrompt string, maxTokens int) (string, error) {
	apiKey := AppConfig.GeminiAPI
	if apiKey == "" {
		return "", fmt.Errorf("GEMINI_API key is not configured")
	}
	reqBody := GeminiRequest{
		Contents: contents,
		SystemInstruction: &GeminiSystemInstruction{
			Parts: []GeminiPart{{Text: sysPrompt}},
		},
		GenerationConfig: map[string]interface{}{
			"temperature":     0.7,
			"maxOutputTokens": maxTokens,
		},
	}

	jsonBytes, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal gemini request: %w", err)
	}

	primaryModel := AppConfig.GeminiModel
	if primaryModel == "" {
		primaryModel = "gemini-3.1-flash-lite"
	}

	fallbackModels := []string{primaryModel, "gemini-3.1-flash-lite", "gemini-3.5-flash", "gemini-flash-latest"}
	// Deduplicate
	modelsToTry := make([]string, 0, len(fallbackModels))
	seen := make(map[string]bool)
	for _, m := range fallbackModels {
		if !seen[m] {
			seen[m] = true
			modelsToTry = append(modelsToTry, m)
		}
	}

	client := &http.Client{Timeout: 30 * time.Second}
	var lastErr error
	var respBytes []byte

	for _, modelName := range modelsToTry {
		url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", modelName)
		req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonBytes))
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		// API key in a header, not the URL query, so it cannot leak
		// into logs, proxies, or error messages that echo the URL.
		req.Header.Set("x-goog-api-key", apiKey)

		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()

		if err != nil {
			lastErr = err
			continue
		}

		if resp.StatusCode == http.StatusOK {
			respBytes = b
			lastErr = nil
			break
		}

		lastErr = fmt.Errorf("gemini API (%s) returned status %d: %s", modelName, resp.StatusCode, string(b))
	}

	if lastErr != nil {
		return "", lastErr
	}

	var geminiResp GeminiResponse
	if err := json.Unmarshal(respBytes, &geminiResp); err != nil {
		return "", fmt.Errorf("failed to unmarshal gemini response: %w", err)
	}

	if geminiResp.Error != nil && geminiResp.Error.Message != "" {
		return "", fmt.Errorf("gemini API error: %s", geminiResp.Error.Message)
	}

	if len(geminiResp.Candidates) == 0 || len(geminiResp.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("empty response candidate from Gemini")
	}

	var replyBuilder strings.Builder
	for _, part := range geminiResp.Candidates[0].Content.Parts {
		replyBuilder.WriteString(part.Text)
	}
	reply := strings.TrimSpace(replyBuilder.String())
	if reply == "" {
		return "", fmt.Errorf("empty response text from Gemini")
	}

	return reply, nil
}

// SummarizeCall asks Gemini to merge a finished call into the caller's
// long-term memory. Falls back to a local excerpt if the API fails, so
// memory and the after-call summary still work offline.
func SummarizeCall(history []GeminiContent, previous string) string {
	var transcript strings.Builder
	for _, turn := range history {
		who := "Penelepon"
		if turn.Role == "model" {
			who = "Asisten"
		}
		for _, part := range turn.Parts {
			transcript.WriteString(who + ": " + part.Text + "\n")
		}
	}
	if transcript.Len() == 0 {
		return previous
	}
	prompt := "Ringkas panggilan ini untuk ingatan jangka panjang asisten. " +
		"Tulis maksimal 5 kalimat Bahasa Indonesia: siapa peneleponnya bila disebut, " +
		"topik dan keputusan penting, janji/tindak lanjut, dan hal personal yang layak diingat. " +
		"Jangan mengarang.\n"
	if previous != "" {
		prompt += "Ingatan sebelumnya: " + previous + "\nGabungkan, yang baru menggantikan yang lama bila bertentangan.\n"
	}
	prompt += "Transkrip:\n" + transcript.String()
	summary, err := geminiGenerate([]GeminiContent{{Role: "user", Parts: []GeminiPart{{Text: prompt}}}},
		"Kamu penulis ringkasan yang ringkas dan akurat.", 400)
	if err != nil || strings.TrimSpace(summary) == "" {
		return fallbackSummary(history, previous)
	}
	return strings.TrimSpace(summary)
}

func fallbackSummary(history []GeminiContent, previous string) string {
	var topics []string
	for _, turn := range history {
		if turn.Role != "user" {
			continue
		}
		for _, part := range turn.Parts {
			t := strings.TrimSpace(part.Text)
			if len(t) > 120 {
				t = t[:120] + "..."
			}
			if t != "" {
				topics = append(topics, t)
			}
		}
	}
	if len(topics) == 0 {
		return previous
	}
	if len(topics) > 5 {
		topics = topics[len(topics)-5:]
	}
	s := "Panggilan terakhir membahas: " + strings.Join(topics, "; ")
	if previous != "" {
		s = previous + " " + s
	}
	return s
}
