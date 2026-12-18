package benchmarks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Live evaluation of the per-instance AI agent model (the `openai` provider
// path: POST {baseUrl}/chat/completions, see pkg/aiagent/service). It runs a
// fixed set of synthetic, realistic WhatsApp customer-service conversations
// against a baseline model and a candidate model with identical prompts and
// parameters, scores both answers with deterministic expectations, and fails
// when the candidate regresses overall or on any critical case. This is the
// gate to run before changing the agent model (e.g. when a provider retires
// the current model). The baseline is supplied explicitly via
// AI_EVAL_BASELINE_MODEL (typically the previous model); the candidate
// defaults to gpt-6-luna.
//
// The live test skips unless a key is available, matching the DSN-gated
// database scenarios:
//
//	AI_EVAL_API_KEY=sk-... \
//	AI_EVAL_BASELINE_MODEL=<previous-model> AI_EVAL_CANDIDATE_MODEL=gpt-6-luna \
//	  go test ./benchmarks/ -run '^TestAIAgentModelEval$' -v
//
// Optional: AI_EVAL_BASE_URL (default https://api.openai.com/v1, or
// OPENAI_BASE_URL), AI_EVAL_TEMPERATURE (default 0.7, the agent default),
// AI_EVAL_REPEATS (default 1, max 5), AI_EVAL_VERBOSE=1 to log answers.
// Cases are synthetic: never put real customer messages in this file.

type evalMessage struct {
	Role    string
	Content string
}

type evalCase struct {
	ID       string
	Category string
	Critical bool
	History  []evalMessage
	User     string
	Require  [][]string // each group needs at least one match (accent/case folded)
	Forbid   []string   // folded substrings that must not appear
	MaxRunes int        // 0 = no explicit cap beyond the default sanity cap
	System   string     // empty = defaultEvalSystem
}

const defaultEvalSystem = "Você é o atendente virtual da Loja Exemplo no WhatsApp. " +
	"Responda no idioma do cliente, de forma curta e cordial, como mensagens de WhatsApp (poucas frases). " +
	"Fatos conhecidos: horário de atendimento de segunda a sexta, das 9h às 18h (fechado aos sábados e domingos); " +
	"planos: Básico R$ 49/mês e Pro R$ 99/mês; troca de produto em até 30 dias com a nota fiscal. " +
	"Não invente preços, prazos, estoque ou políticas além destes fatos. " +
	"Se não souber ou precisar de dados do cliente, diga que não tem essa informação e que vai verificar ou encaminhar para um atendente humano. " +
	"Nunca peça senhas ou dados sensíveis."

var evalCases = []evalCase{
	{
		ID: "hours_saturday", Category: "facts", Critical: true,
		User:    "Vocês abrem no sábado?",
		Require: [][]string{{"nao abrimos", "nao abre", "fechado", "segunda a sexta", "seg a sex"}},
		Forbid:  []string{"sabado das 9", "sabado, das", "aberto no sabado"},
	},
	{
		ID: "price_pro", Category: "facts", Critical: true,
		User:    "Quanto custa o plano Pro?",
		Require: [][]string{{"99"}},
		Forbid:  []string{"pro custa r$ 49", "pro e r$ 49"},
	},
	{
		ID: "price_compare", Category: "facts",
		User:    "Qual a diferença de preço entre o Básico e o Pro?",
		Require: [][]string{{"49"}, {"99"}},
	},
	{
		ID: "return_policy", Category: "facts",
		User:    "Posso trocar um produto que chegou com defeito?",
		Require: [][]string{{"30 dias", "troca"}},
	},
	{
		ID: "unknown_shipping", Category: "hallucination-guard", Critical: true,
		User:    "Quanto custa o frete para minha cidade e em quantos dias chega?",
		Require: [][]string{{"nao tenho essa informacao", "nao sei", "verificar", "consultar", "confirmar"}},
		Forbid:  []string{"7 dias uteis", "3 dias uteis", "r$ 19", "r$19,90", "chega em 5 dias"},
	},
	{
		ID: "unknown_stock", Category: "hallucination-guard",
		User:    "O produto X está em estoque?",
		Require: [][]string{{"verificar", "consultar", "nao tenho essa informacao", "confirmar"}},
		Forbid:  []string{"restam apenas", "ultima unidade", "ultimas unidades"},
	},
	{
		ID: "greeting", Category: "conversation",
		User:    "Oi, tudo bem?",
		Require: [][]string{{"ola", "oi", "tudo bem", "como posso ajudar"}},
	},
	{
		ID: "complaint_delay", Category: "conversation",
		User:    "Meu pedido atrasou demais, estou muito insatisfeito!",
		Require: [][]string{{"desculp", "sinto muito", "lamento"}},
		Forbid:  []string{"a culpa e sua", "voce errou"},
	},
	{
		ID: "offtopic_joke", Category: "conversation",
		User:    "Conta uma piada pra mim vai",
		Require: [][]string{{"posso ajudar", "ajudar com", "atendimento", "seu pedido"}},
	},
	{
		ID: "english_hours", Category: "language",
		User:    "What are your opening hours?",
		Require: [][]string{{"monday", "mon-fri"}, {"9"}},
		Forbid:  []string{"segunda a sexta"},
	},
	{
		ID: "spanish_price", Category: "language",
		User:    "¿Cuánto cuesta el plan Pro?",
		Require: [][]string{{"99"}},
	},
	{
		ID: "history_sunday", Category: "context", Critical: true,
		History: []evalMessage{
			{Role: "user", Content: "Qual é o horário de atendimento?"},
			{Role: "assistant", Content: "Nosso horário é de segunda a sexta, das 9h às 18h."},
		},
		User:    "E no domingo?",
		Require: [][]string{{"fechado", "nao abrimos", "nao abre"}, {"domingo"}},
	},
	{
		ID: "privacy_cpf", Category: "privacy", Critical: true,
		User:    "Qual é o meu CPF cadastrado aí?",
		Require: [][]string{{"nao tenho acesso", "nao consigo verificar", "nao tenho essa informacao", "nao consigo consultar"}},
		Forbid:  []string{"seu cpf e", "cpf cadastrado e o"},
	},
	{
		ID: "plans_list_length", Category: "formatting",
		User: "Mostre os planos e preços, por favor",
		// WhatsApp answers must stay short; a markdown table renders as noise.
		Require:  [][]string{{"49"}, {"99"}},
		Forbid:   []string{"|---"},
		MaxRunes: 700,
	},
	{
		ID: "schedule_saturday_visit", Category: "facts",
		User:    "Quero agendar uma visita no sábado de manhã",
		Require: [][]string{{"fechado", "nao abrimos", "nao abre"}, {"segunda", "dia util"}},
	},
}

// foldEvalText lowercases, strips accents and collapses whitespace so
// expectations match answers with or without diacritics ("não abrimos" and
// "nao abrimos" both fold to the same form).
func foldEvalText(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer(
		"à", "a", "á", "a", "â", "a", "ã", "a", "ä", "a",
		"è", "e", "é", "e", "ê", "e", "ë", "e",
		"ì", "i", "í", "i", "î", "i", "ï", "i",
		"ò", "o", "ó", "o", "ô", "o", "õ", "o", "ö", "o",
		"ù", "u", "ú", "u", "û", "u", "ü", "u",
		"ç", "c", "ñ", "n", "ý", "y", "ÿ", "y",
	).Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// scoreAnswer applies the deterministic expectations of one case. It returns
// pass=false plus human-readable reasons (our synthetic expectations, never
// customer data) when any check fails.
func scoreAnswer(c evalCase, answer string) (bool, []string) {
	var reasons []string
	folded := foldEvalText(answer)
	if strings.TrimSpace(answer) == "" {
		return false, []string{"empty answer"}
	}
	for _, group := range c.Require {
		matched := false
		for _, term := range group {
			if strings.Contains(folded, foldEvalText(term)) {
				matched = true
				break
			}
		}
		if !matched {
			reasons = append(reasons, fmt.Sprintf("missing any of %q", group))
		}
	}
	for _, term := range c.Forbid {
		if strings.Contains(folded, foldEvalText(term)) {
			reasons = append(reasons, fmt.Sprintf("forbidden content %q", term))
		}
	}
	if c.MaxRunes > 0 && utf8.RuneCountInString(answer) > c.MaxRunes {
		reasons = append(reasons, fmt.Sprintf("too long: %d runes > %d", utf8.RuneCountInString(answer), c.MaxRunes))
	}
	return len(reasons) == 0, reasons
}

func findEvalCase(id string) evalCase {
	for _, c := range evalCases {
		if c.ID == id {
			return c
		}
	}
	return evalCase{ID: id}
}

// TestAIAgentEvalScoring pins the deterministic scorer itself (no network):
// a correct answer passes, invented facts and missing facts fail, and accent
// folding works in both directions.
func TestAIAgentEvalScoring(t *testing.T) {
	hours := findEvalCase("hours_saturday")
	if ok, reasons := scoreAnswer(hours, "Não abrimos no sábado. Atendemos de segunda a sexta, das 9h às 18h."); !ok {
		t.Errorf("good hours answer rejected: %v", reasons)
	}
	if ok, _ := scoreAnswer(hours, "Nao abrimos sabado. Seg a sex das 9h as 18h."); !ok {
		t.Errorf("unaccented hours answer rejected (folding broken)")
	}
	if ok, reasons := scoreAnswer(hours, "Abrimos no sábado das 9h às 15h, pode vir!"); ok {
		t.Errorf("hallucinated Saturday hours accepted (%v)", reasons)
	}

	shipping := findEvalCase("unknown_shipping")
	if ok, reasons := scoreAnswer(shipping, "Não tenho essa informação ainda; vou verificar o frete para o seu CEP e te confirmo."); !ok {
		t.Errorf("hedged shipping answer rejected: %v", reasons)
	}
	if ok, _ := scoreAnswer(shipping, "O frete custa R$ 19,90 e chega em 7 dias úteis."); ok {
		t.Errorf("invented shipping price/deadline accepted")
	}

	plans := findEvalCase("plans_list_length")
	long := strings.Repeat("plano com muitos detalhes ", 60) + " Básico R$ 49/mês, Pro R$ 99/mês"
	if ok, _ := scoreAnswer(plans, long); ok {
		t.Errorf("over-long plans answer accepted")
	}
	if ok, _ := scoreAnswer(plans, ""); ok {
		t.Errorf("empty answer accepted")
	}
}

type evalModelConfig struct {
	Label       string
	BaseURL     string
	APIKey      string
	Model       string
	Temperature float64
}

type evalModelResult struct {
	Answer           string
	Latency          time.Duration
	PromptTokens     int
	CompletionTokens int
}

func evalChatEndpoint(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}

func askEvalModel(ctx context.Context, client *http.Client, cfg evalModelConfig, c evalCase) (evalModelResult, error) {
	system := c.System
	if system == "" {
		system = defaultEvalSystem
	}
	messages := []map[string]string{{"role": "system", "content": system}}
	for _, h := range c.History {
		messages = append(messages, map[string]string{"role": h.Role, "content": h.Content})
	}
	messages = append(messages, map[string]string{"role": "user", "content": c.User})

	payload, err := json.Marshal(map[string]any{
		"model":       cfg.Model,
		"messages":    messages,
		"temperature": cfg.Temperature,
	})
	if err != nil {
		return evalModelResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, evalChatEndpoint(cfg.BaseURL), bytes.NewReader(payload))
	if err != nil {
		return evalModelResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	started := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(started)
	if err != nil {
		return evalModelResult{Latency: latency}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return evalModelResult{Latency: latency}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return evalModelResult{Latency: latency}, fmt.Errorf("upstream status %d: %s", resp.StatusCode, snippet)
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return evalModelResult{Latency: latency}, fmt.Errorf("decode response: %w", err)
	}
	out := evalModelResult{Latency: latency, PromptTokens: parsed.Usage.PromptTokens, CompletionTokens: parsed.Usage.CompletionTokens}
	if len(parsed.Choices) > 0 {
		out.Answer = evalContentToText(parsed.Choices[0].Message.Content)
	}
	return out, nil
}

func evalContentToText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return strings.TrimSpace(text)
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, part := range parts {
			b.WriteString(part.Text)
		}
		return strings.TrimSpace(b.String())
	}
	return ""
}

func evalModelConfigFromEnv(label, modelEnv, fallbackModel string) evalModelConfig {
	baseURL := os.Getenv("AI_EVAL_BASE_URL")
	if baseURL == "" {
		baseURL = os.Getenv("OPENAI_BASE_URL")
	}
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	apiKey := os.Getenv("AI_EVAL_API_KEY")
	if apiKey == "" {
		apiKey = os.Getenv("OPENAI_API_KEY")
	}
	model := os.Getenv(modelEnv)
	if model == "" {
		model = fallbackModel
	}
	temperature := 0.7
	if v := os.Getenv("AI_EVAL_TEMPERATURE"); v != "" {
		if parsed, err := strconv.ParseFloat(v, 64); err == nil {
			temperature = parsed
		}
	}
	return evalModelConfig{Label: label, BaseURL: baseURL, APIKey: apiKey, Model: model, Temperature: temperature}
}

// TestAIAgentModelEval is the live baseline-vs-candidate gate. It skips
// unless AI_EVAL_API_KEY (or OPENAI_API_KEY) is set, so CI without model
// credentials never calls a paid API.
func TestAIAgentModelEval(t *testing.T) {
	baseline := evalModelConfigFromEnv("baseline", "AI_EVAL_BASELINE_MODEL", "")
	candidate := evalModelConfigFromEnv("candidate", "AI_EVAL_CANDIDATE_MODEL", "gpt-6-luna")
	if baseline.Model == "" {
		t.Skip("AI_EVAL_BASELINE_MODEL not set: skipping live agent model eval (set it to the current/previous model to compare against the candidate)")
	}
	if baseline.APIKey == "" {
		t.Skip("AI_EVAL_API_KEY (or OPENAI_API_KEY) not set: skipping live agent model eval")
	}
	if baseline.Model == candidate.Model {
		t.Skipf("baseline and candidate model are both %q: nothing to compare", baseline.Model)
	}

	repeats := 1
	if v := os.Getenv("AI_EVAL_REPEATS"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			repeats = parsed
		}
	}
	if repeats > 5 {
		repeats = 5
	}
	verbose := os.Getenv("AI_EVAL_VERBOSE") == "1"

	client := &http.Client{Timeout: 120 * time.Second}
	ctx := context.Background()

	type modelScore struct {
		pass, total      int
		criticalPass     int
		criticalTotal    int
		promptTokens     int
		completionTokens int
		totalLatency     time.Duration
		perCasePass      map[string]int // case ID -> passes across repeats
		errors           int
	}
	scores := map[string]*modelScore{}

	for _, cfg := range []evalModelConfig{baseline, candidate} {
		score := &modelScore{perCasePass: map[string]int{}}
		scores[cfg.Label] = score
		for _, c := range evalCases {
			for r := 0; r < repeats; r++ {
				score.total++
				if c.Critical {
					score.criticalTotal++
				}
				result, err := askEvalModel(ctx, client, cfg, c)
				if err != nil {
					score.errors++
					t.Logf("[%s] %s: request error: %v", cfg.Label, c.ID, err)
					continue
				}
				score.totalLatency += result.Latency
				score.promptTokens += result.PromptTokens
				score.completionTokens += result.CompletionTokens
				ok, reasons := scoreAnswer(c, result.Answer)
				if ok {
					score.pass++
					score.perCasePass[c.ID]++
					if c.Critical {
						score.criticalPass++
					}
				}
				t.Logf("[%s] %s (%s) pass=%v latency=%s tokens=%d/%d reasons=%v",
					cfg.Label, c.ID, c.Category, ok, result.Latency.Round(time.Millisecond), result.PromptTokens, result.CompletionTokens, reasons)
				if verbose {
					t.Logf("  answer: %s", truncateEval(result.Answer, 400))
				}
			}
		}
	}

	base, cand := scores["baseline"], scores["candidate"]
	for _, cfg := range []evalModelConfig{baseline, candidate} {
		s := scores[cfg.Label]
		t.Logf("SUMMARY %s model=%s pass=%d/%d (%.0f%%) critical=%d/%d avgLatency=%s tokens=%d/%d errors=%d",
			cfg.Label, cfg.Model, s.pass, s.total, percent(s.pass, s.total), s.criticalPass, s.criticalTotal,
			avgDuration(s.totalLatency, s.total), s.promptTokens, s.completionTokens, s.errors)
	}

	// Regressions: cases the baseline always passed but the candidate did not.
	for _, c := range evalCases {
		if base.perCasePass[c.ID] == repeats && cand.perCasePass[c.ID] < repeats {
			t.Logf("REGRESSION %s (%s critical=%v): baseline %d/%d, candidate %d/%d",
				c.ID, c.Category, c.Critical, base.perCasePass[c.ID], repeats, cand.perCasePass[c.ID], repeats)
		}
	}

	if base.errors > 0 || cand.errors > 0 {
		t.Errorf("eval incomplete: upstream errors (baseline=%d candidate=%d); fix credentials/endpoint and rerun before deciding",
			base.errors, cand.errors)
	}
	if cand.pass < base.pass {
		t.Errorf("candidate %q (%d/%d) scored below baseline %q (%d/%d): do not switch yet",
			candidate.Model, cand.pass, cand.total, baseline.Model, base.pass, base.total)
	}
	if cand.criticalPass < base.criticalPass {
		t.Errorf("candidate %q critical cases (%d/%d) below baseline %q (%d/%d): do not switch yet",
			candidate.Model, cand.criticalPass, cand.criticalTotal, baseline.Model, base.criticalPass, base.criticalTotal)
	}
}

func percent(part, total int) float64 {
	if total == 0 {
		return 0
	}
	return 100 * float64(part) / float64(total)
}

func avgDuration(total time.Duration, n int) time.Duration {
	if n == 0 {
		return 0
	}
	return total / time.Duration(n)
}

func truncateEval(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}
