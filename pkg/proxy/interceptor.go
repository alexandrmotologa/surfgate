package proxy

import (
	"regexp"
	"strings"
)

var recencyRegex = regexp.MustCompile(`(?i)\b(latest|news|today|yesterday|tomorrow|current|currently|recent|recently|price|stock|weather|version|release|changelog|roadmap|update|updates|schedule|scores?|2024|2025|2026|2027)\b`)
var factualQueryRegex = regexp.MustCompile(`(?i)\b(who is|who was|who won|when did|what happened to|what is the price|where is|how much is)\b`)
var codeGreetingRegex = regexp.MustCompile(`(?i)^(hi|hello|hey|good morning|good evening|thanks|thank you|write a function|implement|refactor|write a script|create a class)\b`)
var pronounRegex = regexp.MustCompile(`(?i)\b(it|its|this|that|they|their|he|his|she|her|the company|the project|the mission|the framework|the tool|the library)\b`)
var ellipticalOpenerRegex = regexp.MustCompile(`(?i)^(and|what about|how about|why|when|where)\b`)

// QueryClassifier detects whether an incoming LLM prompt requires real-time web search grounding.
type QueryClassifier struct {
	forceSearch bool
}

// NewQueryClassifier creates a classifier instance.
func NewQueryClassifier(forceSearch bool) *QueryClassifier {
	return &QueryClassifier{forceSearch: forceSearch}
}

// ClassificationResult contains the intent detection decision and the extracted search query.
type ClassificationResult struct {
	ShouldSearch bool   `json:"should_search"`
	SearchQuery  string `json:"search_query"`
	Trigger      string `json:"trigger"`
}

// Classify analyzes the user prompt and header overrides.
func (c *QueryClassifier) Classify(userPrompt string, headerOverride string) ClassificationResult {
	cleanPrompt := strings.TrimSpace(userPrompt)
	if cleanPrompt == "" {
		return ClassificationResult{ShouldSearch: false}
	}

	// 1. Check header override
	switch strings.ToLower(strings.TrimSpace(headerOverride)) {
	case "always", "true", "1", "force":
		return ClassificationResult{
			ShouldSearch: true,
			SearchQuery:  extractCleanSearchQuery(cleanPrompt),
			Trigger:      "header_force",
		}
	case "never", "false", "0":
		return ClassificationResult{
			ShouldSearch: false,
			Trigger:      "header_disable",
		}
	}

	// 2. Check global configuration
	if c.forceSearch {
		return ClassificationResult{
			ShouldSearch: true,
			SearchQuery:  extractCleanSearchQuery(cleanPrompt),
			Trigger:      "config_force_search",
		}
	}

	// 3. Check explicit prompt prefix triggers
	lower := strings.ToLower(cleanPrompt)
	if strings.HasPrefix(lower, "!search ") || strings.HasPrefix(lower, "/search ") || strings.HasPrefix(lower, "?search ") {
		parts := strings.SplitN(cleanPrompt, " ", 2)
		query := ""
		if len(parts) > 1 {
			query = strings.TrimSpace(parts[1])
		}
		return ClassificationResult{
			ShouldSearch: true,
			SearchQuery:  query,
			Trigger:      "prompt_prefix_directive",
		}
	}

	if strings.HasPrefix(lower, "!nosearch ") || strings.HasPrefix(lower, "/nosearch ") {
		return ClassificationResult{
			ShouldSearch: false,
			Trigger:      "prompt_prefix_negative",
		}
	}

	// 4. Quick reject for simple conversational greetings or pure local code prompts
	if codeGreetingRegex.MatchString(cleanPrompt) && !recencyRegex.MatchString(cleanPrompt) {
		return ClassificationResult{
			ShouldSearch: false,
			Trigger:      "conversational_or_code",
		}
	}

	// 5. Pattern matching for recency and factual search triggers
	if recencyRegex.MatchString(cleanPrompt) {
		return ClassificationResult{
			ShouldSearch: true,
			SearchQuery:  extractCleanSearchQuery(cleanPrompt),
			Trigger:      "recency_keyword_match",
		}
	}

	if factualQueryRegex.MatchString(cleanPrompt) {
		return ClassificationResult{
			ShouldSearch: true,
			SearchQuery:  extractCleanSearchQuery(cleanPrompt),
			Trigger:      "factual_question_match",
		}
	}

	return ClassificationResult{
		ShouldSearch: false,
		Trigger:      "default_pass_through",
	}
}

var conversationalPrefixes = []string{
	"can you tell me ", "can you search for ", "search for ", "please find ",
	"what do you know about ", "give me information on ", "look up ", "tell me about ",
}

func extractCleanSearchQuery(prompt string) string {
	q := strings.TrimSpace(prompt)
	lower := strings.ToLower(q)

	for _, prefix := range conversationalPrefixes {
		if strings.HasPrefix(lower, prefix) {
			q = strings.TrimSpace(q[len(prefix):])
			break
		}
	}

	// Strip trailing punctuation like '?'
	q = strings.TrimRight(q, "?!.")
	return strings.TrimSpace(q)
}

// ResolveContextualQuery inspects conversational history to resolve pronouns or elliptical queries.
func (c *QueryClassifier) ResolveContextualQuery(messages []ChatMessage, currentQuery string) string {
	if len(messages) <= 1 || strings.TrimSpace(currentQuery) == "" {
		return currentQuery
	}

	words := strings.Fields(currentQuery)
	needsContext := pronounRegex.MatchString(currentQuery) ||
		(len(words) <= 5 && ellipticalOpenerRegex.MatchString(currentQuery))

	if !needsContext {
		return currentQuery
	}

	// Look backwards for candidate entity in previous messages
	var candidateSubject string
	for i := len(messages) - 2; i >= 0; i-- {
		prevContent := strings.TrimSpace(messages[i].Content)
		if prevContent == "" {
			continue
		}

		subject := extractProminentEntity(prevContent)
		if subject != "" {
			candidateSubject = subject
			break
		}
	}

	if candidateSubject != "" && !strings.Contains(strings.ToLower(currentQuery), strings.ToLower(candidateSubject)) {
		// Replace leading pronoun or prepend subject
		cleanedQuery := pronounRegex.ReplaceAllString(currentQuery, candidateSubject)
		if cleanedQuery == currentQuery {
			return candidateSubject + " " + currentQuery
		}
		return cleanedQuery
	}

	return currentQuery
}

// extractProminentEntity finds potential subject nouns or capitalized named entities in previous text.
func extractProminentEntity(text string) string {
	// 1. Quoted terms take precedence
	quoteRegex := regexp.MustCompile(`"([^"]+)"|'([^']+)'`)
	if match := quoteRegex.FindStringSubmatch(text); len(match) > 1 {
		val := match[1]
		if val == "" {
			val = match[2]
		}
		if len(val) > 2 && len(val) < 40 {
			return val
		}
	}

	// 2. Scan first sentence for primary noun phrase
	sentences := strings.Split(text, ".")
	if len(sentences) == 0 {
		return ""
	}
	firstSentence := sentences[0]
	words := strings.Fields(firstSentence)

	var candidates []string
	for _, w := range words {
		wClean := strings.Trim(w, ",;:!?'\"()")
		if len(wClean) > 2 && !defaultStopwordsList[strings.ToLower(wClean)] {
			candidates = append(candidates, wClean)
			if len(candidates) >= 3 {
				break
			}
		}
	}

	if len(candidates) > 0 {
		return strings.Join(candidates, " ")
	}
	return ""
}

var defaultStopwordsList = map[string]bool{
	"what": true, "when": true, "where": true, "which": true, "who": true,
	"why": true, "how": true, "the": true, "is": true, "are": true,
	"can": true, "you": true, "tell": true, "me": true, "about": true,
	"explain": true, "please": true, "give": true, "does": true,
}
