package main

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	GroqAPI          string
	GeminiAPI        string
	GeminiModel      string
	OpenAIAPI        string
	ElevenAPI        string
	SystemPrompt     string
	PromptLang       string
	TTSEngine        string // "geminitts", "edgetts", "elevenlabs", "openai", "animetts", "google"
	TTSCharacter     string
	TTSVoice         string // Voice for Gemini TTS ("Puck", "Kore", "Aoede"), Edge TTS ("ms-MY-YasminNeural"), OpenAI ("nova")
	ElevenVoiceID    string // ElevenLabs Voice ID
	TTSLang          string
	TTSSpeed         float64
	TTSPitch         string // Edge TTS Pitch (e.g. "+0Hz", "-1Hz")
	Owners           []string
	MemoryFile       string
	SummaryAfterCall bool
}

var AppConfig *Config

const DefaultSystemPrompt = `Kamu adalah asisten suara AI pintar yang sedang berbicara lewat panggilan telepon WhatsApp.
Aturan penting:
1. Jawablah dengan SINGKAT, RAMAH, dan ALAMI (maksimal 1-2 kalimat pendek, maksimal 25 kata).
2. JANGAN memberikan jawaban yang terlalu panjang, bertele-tele, atau berbentuk daftar agar suara telepon tidak terpotong.
3. JANGAN gunakan format markdown seperti bintang (*), pagar (#), bullet point (-), atau simbol tabel.
4. Gunakan Bahasa Indonesia yang santai dan sopan.`

func LoadConfig() *Config {
	_ = godotenv.Load(".env")
	_ = godotenv.Load("../.env")

	groqAPI := os.Getenv("GROQ_API")
	if groqAPI == "" {
		groqAPI = os.Getenv("GROQ_API_KEY")
	}

	geminiAPI := os.Getenv("GEMINI_API")
	if geminiAPI == "" {
		geminiAPI = os.Getenv("GEMINI_API_KEY")
	}

	openAIAPI := os.Getenv("OPENAI_API")
	if openAIAPI == "" {
		openAIAPI = os.Getenv("OPENAI_API_KEY")
	}

	elevenAPI := os.Getenv("ELEVENLABS_API")
	if elevenAPI == "" {
		elevenAPI = os.Getenv("ELEVEN_API")
	}
	if elevenAPI == "" {
		elevenAPI = os.Getenv("ELEVENLABS_API_KEY")
	}

	geminiModel := os.Getenv("GEMINI_MODEL")
	if geminiModel == "" {
		geminiModel = "gemini-3.1-flash-lite"
	}

	sysPrompt := os.Getenv("SYSTEM_PROMPT")
	if sysPrompt == "" {
		sysPrompt = DefaultSystemPrompt
	}

	promptLang := os.Getenv("PROMPT_LANG")
	if promptLang == "" {
		promptLang = "id"
	}

	ttsEngine := strings.ToLower(strings.TrimSpace(os.Getenv("TTS_ENGINE")))
	if ttsEngine == "" {
		if elevenAPI != "" {
			ttsEngine = "elevenlabs"
		} else if openAIAPI != "" {
			ttsEngine = "openai"
		} else {
			ttsEngine = "edgetts"
		}
	}

	ttsChar := os.Getenv("TTS_CHARACTER")
	if ttsChar == "" {
		ttsChar = "特别周 Special Week (Umamusume Pretty Derby)"
	}

	ttsVoice := os.Getenv("TTS_VOICE")
	if ttsVoice == "" {
		if ttsEngine == "edgetts" {
			ttsVoice = "ms-MY-YasminNeural"
		} else if ttsEngine == "geminitts" {
			ttsVoice = "Puck"
		} else {
			ttsVoice = "nova"
		}
	}

	elevenVoiceID := os.Getenv("ELEVEN_VOICE_ID")
	if elevenVoiceID == "" {
		elevenVoiceID = os.Getenv("ELEVENLABS_VOICE_ID")
	}
	if elevenVoiceID == "" {
		elevenVoiceID = "21m00Tcm4TlvDq8ikWAM" // Rachel
	}

	ttsLang := os.Getenv("TTS_LANG")
	if ttsLang == "" {
		ttsLang = "Mix"
	}

	ttsSpeedStr := os.Getenv("TTS_SPEED")
	ttsSpeed := 1.0
	if ttsSpeedStr != "" {
		if val, err := strconv.ParseFloat(ttsSpeedStr, 64); err == nil && val > 0 {
			ttsSpeed = val
		}
	}

	ttsPitch := os.Getenv("TTS_PITCH")
	if ttsPitch == "" {
		ttsPitch = "-1Hz"
	}

	ownerStr := os.Getenv("OWNER")
	var owners []string
	if ownerStr != "" {
		parts := strings.Split(ownerStr, ",")
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				owners = append(owners, p)
			}
		}
	}

	memoryFile := os.Getenv("MEMORY_FILE")
	summaryAfter := true
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("SUMMARY_AFTER_CALL"))); v == "false" || v == "0" || v == "off" {
		summaryAfter = false
	}

	AppConfig = &Config{
		GroqAPI:          groqAPI,
		GeminiAPI:        geminiAPI,
		GeminiModel:      geminiModel,
		OpenAIAPI:        openAIAPI,
		ElevenAPI:        elevenAPI,
		SystemPrompt:     sysPrompt,
		PromptLang:       promptLang,
		TTSEngine:        ttsEngine,
		TTSCharacter:     ttsChar,
		TTSVoice:         ttsVoice,
		ElevenVoiceID:    elevenVoiceID,
		TTSLang:          ttsLang,
		TTSSpeed:         ttsSpeed,
		TTSPitch:         ttsPitch,
		Owners:           owners,
		MemoryFile:       memoryFile,
		SummaryAfterCall: summaryAfter,
	}

	if AppConfig.GroqAPI == "" {
		log.Println("[WARNING] GROQ_API key is missing in .env! STT functionality might fail.")
	}
	if AppConfig.GeminiAPI == "" {
		log.Println("[WARNING] GEMINI_API key is missing in .env! AI chat functionality might fail.")
	}

	tempDir := filepath.Join(".", "temp")
	_ = os.MkdirAll(tempDir, 0755)

	return AppConfig
}

// normalizePhone keeps digits only, dropping JID suffixes like
// "@s.whatsapp.net" or device parts like ":12".
func normalizePhone(s string) string {
	s = strings.Split(s, "@")[0]
	s = strings.Split(s, ":")[0]
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func IsOwner(sender string) bool {
	if len(AppConfig.Owners) == 0 {
		return true
	}
	cleanedSender := normalizePhone(sender)
	if cleanedSender == "" {
		return false
	}
	for _, owner := range AppConfig.Owners {
		// Exact match only: prefix/suffix matching let any number that
		// merely starts or ends with an owner's number pass as owner.
		if cleanedSender == normalizePhone(owner) {
			return true
		}
	}
	return false
}
