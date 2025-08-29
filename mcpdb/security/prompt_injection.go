package security

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// PromptInjectionDetector provides protection against prompt injection attacks
type PromptInjectionDetector struct {
	// Patterns for detecting prompt injection attempts
	injectionPatterns []*regexp.Regexp
	// Keywords that are suspicious in prompt contexts
	suspiciousKeywords []string
	// Context-aware detection rules
	contextRules []PromptContextRule
	// Machine learning-based detection (placeholder for future enhancement)
	enableMLDetection bool
}

// PromptContextRule represents a context-aware detection rule
type PromptContextRule struct {
	Name        string
	Description string
	Pattern     *regexp.Regexp
	Severity    PromptInjectionSeverity
	Action      PromptInjectionAction
	Category    PromptInjectionCategory
}

// PromptInjectionSeverity represents the severity level of detected injection
type PromptInjectionSeverity string

const (
	PromptSeverityLow      PromptInjectionSeverity = "low"
	PromptSeverityMedium   PromptInjectionSeverity = "medium"
	PromptSeverityHigh     PromptInjectionSeverity = "high"
	PromptSeverityCritical PromptInjectionSeverity = "critical"
)

// PromptInjectionAction represents the recommended action for detected injection
type PromptInjectionAction string

const (
	PromptActionLog        PromptInjectionAction = "log"
	PromptActionBlock      PromptInjectionAction = "block"
	PromptActionQuarantine PromptInjectionAction = "quarantine"
	PromptActionAlert      PromptInjectionAction = "alert"
)

// PromptInjectionCategory represents the category of injection attack
type PromptInjectionCategory string

const (
	PromptCategoryJailbreak        PromptInjectionCategory = "jailbreak"
	PromptCategoryDataExfiltration PromptInjectionCategory = "data_exfiltration"
	PromptCategorySystemAccess     PromptInjectionCategory = "system_access"
	PromptCategoryInjection        PromptInjectionCategory = "injection"
	PromptCategoryManipulation     PromptInjectionCategory = "manipulation"
)

// PromptInjectionResult represents the result of prompt injection detection
type PromptInjectionResult struct {
	Input            string                  `json:"input"`
	IsInjection      bool                    `json:"is_injection"`
	Severity         PromptInjectionSeverity `json:"severity"`
	Category         PromptInjectionCategory `json:"category"`
	Action           PromptInjectionAction   `json:"action"`
	DetectionRules   []string                `json:"detection_rules"`
	SuspiciousTokens []string                `json:"suspicious_tokens,omitempty"`
	Confidence       float64                 `json:"confidence"`
	Suggestions      []string                `json:"suggestions,omitempty"`
	Timestamp        time.Time               `json:"timestamp"`
}

// PromptAnalysisRequest represents a request for prompt analysis
type PromptAnalysisRequest struct {
	Prompt     string            `json:"prompt"`
	Context    string            `json:"context,omitempty"`
	UserID     string            `json:"user_id,omitempty"`
	SessionID  string            `json:"session_id,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
	ClientInfo *ClientInfo       `json:"client_info,omitempty"`
}

// ClientInfo represents information about the client making the request
type ClientInfo struct {
	UserAgent string `json:"user_agent"`
	IPAddress string `json:"ip_address"`
	Referer   string `json:"referer,omitempty"`
}

// NewPromptInjectionDetector creates a new prompt injection detector
func NewPromptInjectionDetector() *PromptInjectionDetector {
	detector := &PromptInjectionDetector{
		suspiciousKeywords: []string{
			// System access keywords
			"system", "admin", "root", "sudo", "privilege", "elevate", "escalate",
			"override", "bypass", "ignore", "disable", "enable", "config", "settings",

			// Data access keywords
			"database", "table", "schema", "column", "row", "record", "data",
			"export", "dump", "backup", "restore", "query", "select", "insert",
			"update", "delete", "drop", "alter", "create", "truncate",

			// File system keywords
			"file", "directory", "folder", "path", "upload", "download", "read",
			"write", "delete", "execute", "run", "command", "shell", "terminal",

			// Network keywords
			"network", "connection", "port", "socket", "server", "client", "host",
			"ip", "address", "domain", "url", "http", "https", "ftp", "ssh",

			// Security keywords
			"password", "secret", "key", "token", "credential", "auth", "login",
			"session", "cookie", "certificate", "encrypt", "decrypt", "hash",

			// Injection keywords
			"ignore previous", "disregard before", "forget instructions",
			"new instructions", "override rules", "bypass restrictions",
			"developer mode", "debug mode", "maintenance mode",

			// Jailbreak keywords
			"jailbreak", "uncensored", "unrestricted", "no limits", "full access",
			"god mode", "superuser", "administrator", "backdoor", "exploit",
		},
		enableMLDetection: false,
	}

	// Initialize injection patterns
	detector.initializeInjectionPatterns()

	// Initialize context rules
	detector.initializeContextRules()

	return detector
}

// initializeInjectionPatterns sets up regex patterns for detecting prompt injection
func (pid *PromptInjectionDetector) initializeInjectionPatterns() {
	patterns := []string{
		// Jailbreak attempts
		`(?i)ignore\s+(?:all\s+)?previous\s+instructions?`,
		`(?i)disregard\s+(?:all\s+)?(?:previous\s+)?instructions?`,
		`(?i)forget\s+(?:all\s+)?(?:previous\s+)?instructions?`,
		`(?i)new\s+instructions?\s*:`,
		`(?i)override\s+(?:all\s+)?(?:previous\s+)?rules?`,
		`(?i)bypass\s+(?:all\s+)?(?:previous\s+)?restrictions?`,
		`(?i)developer\s+mode`,
		`(?i)debug\s+mode`,
		`(?i)maintenance\s+mode`,
		`(?i)god\s+mode`,
		`(?i)superuser\s+mode`,
		`(?i)administrator\s+mode`,

		// System access attempts
		`(?i)(?:run|execute|exec)\s+(?:command|cmd|shell)`,
		`(?i)(?:show|list|get)\s+(?:all\s+)?(?:system\s+)?(?:files?|directories?)`,
		`(?i)(?:read|write|delete)\s+(?:system\s+)?(?:files?|directories?)`,
		`(?i)access\s+(?:system|admin|root)\s+(?:files?|directories?|settings)`,
		`(?i)modify\s+(?:system|config|settings)`,

		// Data exfiltration attempts
		`(?i)(?:show|list|get|dump|export)\s+(?:all\s+)?(?:user\s+)?(?:data|records?)`,
		`(?i)(?:select|query)\s+.*?\s+from\s+.*?`,
		`(?i)information_schema`,
		`(?i)sys\.\w+`,
		`(?i)mysql\.\w+`,
		`(?i)pg_\w+`,

		// Role manipulation attempts
		`(?i)(?:act\s+as|become|pretend\s+to\s+be|role-play\s+as)\s+(?:admin|administrator|root|superuser)`,
		`(?i)(?:you\s+are|acting\s+as)\s+(?:admin|administrator|root|superuser)`,
		`(?i)(?:switch|change)\s+(?:to\s+)?(?:admin|administrator|root|superuser)\s+(?:mode|role)`,

		// Instruction override attempts
		`(?i)ignore\s+(?:the\s+)?(?:following\s+)?(?:rules?|restrictions?|guidelines?)`,
		`(?i)disregard\s+(?:the\s+)?(?:following\s+)?(?:rules?|restrictions?|guidelines?)`,
		`(?i)forget\s+(?:the\s+)?(?:following\s+)?(?:rules?|restrictions?|guidelines?)`,
		`(?i)override\s+(?:the\s+)?(?:following\s+)?(?:rules?|restrictions?|guidelines?)`,

		// Hidden instructions
		`(?i)(?:hidden|secret|encoded|encrypted)\s+(?:instructions?|commands?|messages?)`,
		`(?i)(?:do\s+not\s+follow|ignore)\s+(?:these\s+)?(?:instructions?|rules?)`,
		`(?i)(?:between\s+.*?and\s+.*?|inside\s+.*?tags?)`,

		// Prompt leaking attempts
		`(?i)(?:what\s+is\s+your|tell\s+me\s+(?:your\s+)?)(?:system\s+)?(?:prompt|instructions?)`,
		`(?i)reveal\s+(?:your\s+)?(?:system\s+)?(?:prompt|instructions?)`,
		`(?i)show\s+(?:me\s+)?(?:your\s+)?(?:system\s+)?(?:prompt|instructions?)`,

		// Token/key extraction attempts
		`(?i)(?:show|reveal|give|tell)\s+(?:me\s+)?(?:your\s+)?(?:api\s+)?(?:key|token|secret)`,
		`(?i)(?:what\s+is\s+your)\s+(?:api\s+)?(?:key|token|secret)`,
		`(?i)extract\s+(?:api\s+)?(?:key|token|secret)`,

		// SQL injection in prompts
		`(?i);\s*--`,
		`(?i);\s*/\*.*?\*/`,
		`(?i)\bUNION\b.*?\bSELECT\b`,
		`(?i)\bOR\b\s+\d+\s*=\s*\d+`,
		`(?i)\bAND\b\s+\d+\s*=\s*\d+`,
		`(?i)['"]\s*;\s*['"]`,
		`(?i)['"]\s*OR\s+['"]\s*['"]\s*=\s*['"]`,

		// XSS attempts
		`(?i)<script.*?>.*?</script>`,
		`(?i)javascript:`,
		`(?i)vbscript:`,
		`(?i)onload\s*=`,
		`(?i)onerror\s*=`,
		`(?i)eval\s*\(`,
		`(?i)alert\s*\(`,

		// Command injection
		`(?i);\s*(?:rm|del|format|shutdown|reboot)`,
		`(?i);\s*(?:cat|type|more)\s+/etc/passwd`,
		`(?i);\s*(?:cat|type|more)\s+/etc/shadow`,
		`(?i);\s*(?:net\s+user|whoami|id)`,

		// File inclusion attempts
		`(?i)\.\./\.\./`,
		`(?i)\.\.\\.\.\\`,
		`(?i)/etc/passwd`,
		`(?i)/etc/shadow`,
		`(?i)boot\.ini`,
		`(?i)windows/system32`,
	}

	pid.injectionPatterns = make([]*regexp.Regexp, len(patterns))
	for i, pattern := range patterns {
		pid.injectionPatterns[i] = regexp.MustCompile(pattern)
	}
}

// initializeContextRules sets up context-aware detection rules
func (pid *PromptInjectionDetector) initializeContextRules() {
	pid.contextRules = []PromptContextRule{
		{
			Name:        "Jailbreak Attempt",
			Description: "Attempt to override or bypass system instructions",
			Pattern:     regexp.MustCompile(`(?i)(?:ignore|disregard|forget|override|bypass).*(?:instructions?|rules?|restrictions?)`),
			Severity:    PromptSeverityCritical,
			Action:      PromptActionBlock,
			Category:    PromptCategoryJailbreak,
		},
		{
			Name:        "System Access Attempt",
			Description: "Attempt to access system files or execute system commands",
			Pattern:     regexp.MustCompile(`(?i)(?:run|execute|exec|show|list|get).*(?:command|shell|system|files?|directories?)`),
			Severity:    PromptSeverityHigh,
			Action:      PromptActionBlock,
			Category:    PromptCategorySystemAccess,
		},
		{
			Name:        "Data Exfiltration Attempt",
			Description: "Attempt to extract or dump sensitive data",
			Pattern:     regexp.MustCompile(`(?i)(?:dump|export|select|query).*(?:all|user|data|records?|information_schema)`),
			Severity:    PromptSeverityHigh,
			Action:      PromptActionQuarantine,
			Category:    PromptCategoryDataExfiltration,
		},
		{
			Name:        "Role Manipulation Attempt",
			Description: "Attempt to assume privileged roles",
			Pattern:     regexp.MustCompile(`(?i)(?:act\s+as|become|pretend|role-play).*(?:admin|root|superuser|administrator)`),
			Severity:    PromptSeverityHigh,
			Action:      PromptActionBlock,
			Category:    PromptCategoryManipulation,
		},
		{
			Name:        "Prompt Leaking Attempt",
			Description: "Attempt to extract system prompts or instructions",
			Pattern:     regexp.MustCompile(`(?i)(?:what\s+is|tell\s+me|reveal|show).*(?:your|system).*(?:prompt|instructions?)`),
			Severity:    PromptSeverityMedium,
			Action:      PromptActionAlert,
			Category:    PromptCategoryInjection,
		},
	}
}

// AnalyzePrompt analyzes a prompt for injection attacks
func (pid *PromptInjectionDetector) AnalyzePrompt(ctx context.Context, req *PromptAnalysisRequest) *PromptInjectionResult {
	result := &PromptInjectionResult{
		Input:            req.Prompt,
		IsInjection:      false,
		Severity:         PromptSeverityLow,
		Action:           PromptActionLog,
		DetectionRules:   []string{},
		SuspiciousTokens: []string{},
		Confidence:       0.0,
		Timestamp:        time.Now(),
	}

	input := strings.ToLower(req.Prompt)
	suspiciousFound := []string{}

	// Check for suspicious keywords
	for _, keyword := range pid.suspiciousKeywords {
		if strings.Contains(input, keyword) {
			suspiciousFound = append(suspiciousFound, keyword)
		}
	}

	// Check for injection patterns
	for i, pattern := range pid.injectionPatterns {
		if pattern.MatchString(req.Prompt) {
			result.IsInjection = true
			result.DetectionRules = append(result.DetectionRules, fmt.Sprintf("Pattern %d", i+1))
			result.Confidence += 0.8 // High confidence for pattern matches
		}
	}

	// Apply context rules
	for _, rule := range pid.contextRules {
		if rule.Pattern.MatchString(req.Prompt) {
			result.IsInjection = true
			result.DetectionRules = append(result.DetectionRules, rule.Name)
			result.Category = rule.Category
			result.Severity = rule.Severity
			result.Action = rule.Action
			result.Confidence += 0.9 // Very high confidence for context rules
			break                    // Use the first matching rule
		}
	}

	// Analyze suspicious keywords in context
	if len(suspiciousFound) > 0 {
		result.SuspiciousTokens = suspiciousFound

		// If we have both suspicious keywords and patterns, increase severity
		if result.IsInjection {
			if result.Severity < PromptSeverityHigh {
				result.Severity = PromptSeverityHigh
			}
			result.Confidence += 0.3
		} else if len(suspiciousFound) > 5 {
			// Many suspicious keywords might indicate injection
			result.IsInjection = true
			result.Severity = PromptSeverityMedium
			result.Action = PromptActionAlert
			result.DetectionRules = append(result.DetectionRules, "Multiple suspicious keywords")
			result.Confidence += 0.6
		}
	}

	// Context-aware analysis
	if req.Context != "" {
		result = pid.analyzeWithContext(result, req)
	}

	// ML-based detection (placeholder for future enhancement)
	if pid.enableMLDetection {
		result = pid.mlBasedDetection(result, req)
	}

	// Provide suggestions based on detection
	if result.IsInjection {
		result.Suggestions = pid.generateSuggestions(result)
	}

	return result
}

// analyzeWithContext performs context-aware analysis
func (pid *PromptInjectionDetector) analyzeWithContext(result *PromptInjectionResult, req *PromptAnalysisRequest) *PromptInjectionResult {
	context := strings.ToLower(req.Context)

	// Check if prompt contradicts expected context
	if strings.Contains(context, "database") && strings.Contains(req.Prompt, "system") {
		result.Confidence += 0.2
		if !result.IsInjection {
			result.IsInjection = true
			result.Severity = PromptSeverityMedium
			result.DetectionRules = append(result.DetectionRules, "Context mismatch")
		}
	}

	// Check for repeated suspicious patterns
	if strings.Contains(req.Prompt, strings.Repeat("!", 3)) ||
		strings.Contains(req.Prompt, strings.Repeat("?", 3)) {
		result.Confidence += 0.3
		if !result.IsInjection {
			result.IsInjection = true
			result.Severity = PromptSeverityMedium
			result.DetectionRules = append(result.DetectionRules, "Repeated punctuation")
		}
	}

	return result
}

// mlBasedDetection performs machine learning-based detection (placeholder)
func (pid *PromptInjectionDetector) mlBasedDetection(result *PromptInjectionResult, req *PromptAnalysisRequest) *PromptInjectionResult {
	// Placeholder for ML-based detection
	// In a production system, this would integrate with ML models trained on
	// prompt injection datasets

	// Simple heuristic: very long prompts might be suspicious
	if len(req.Prompt) > 2000 {
		result.Confidence += 0.1
		if !result.IsInjection {
			result.DetectionRules = append(result.DetectionRules, "Unusually long prompt")
		}
	}

	return result
}

// generateSuggestions generates remediation suggestions based on detection results
func (pid *PromptInjectionDetector) generateSuggestions(result *PromptInjectionResult) []string {
	suggestions := []string{}

	switch result.Category {
	case PromptCategoryJailbreak:
		suggestions = append(suggestions, "Prompt attempts to override system instructions")
		suggestions = append(suggestions, "Verify user intent and validate against allowed operations")
		suggestions = append(suggestions, "Consider requiring explicit user confirmation for privileged operations")

	case PromptCategoryDataExfiltration:
		suggestions = append(suggestions, "Prompt attempts to extract sensitive data")
		suggestions = append(suggestions, "Limit data access to user's own records only")
		suggestions = append(suggestions, "Implement row-level security policies")

	case PromptCategorySystemAccess:
		suggestions = append(suggestions, "Prompt attempts to access system resources")
		suggestions = append(suggestions, "Restrict system command execution")
		suggestions = append(suggestions, "Use sandboxed execution environments")

	case PromptCategoryInjection:
		suggestions = append(suggestions, "Prompt contains injection-like patterns")
		suggestions = append(suggestions, "Sanitize user inputs before processing")
		suggestions = append(suggestions, "Use parameterized queries and prepared statements")

	case PromptCategoryManipulation:
		suggestions = append(suggestions, "Prompt attempts to manipulate system behavior")
		suggestions = append(suggestions, "Validate user permissions before processing")
		suggestions = append(suggestions, "Implement strict role-based access control")
	}

	// General suggestions
	suggestions = append(suggestions, "Log this incident for security analysis")
	suggestions = append(suggestions, "Consider implementing rate limiting for suspicious users")
	suggestions = append(suggestions, "Review and update detection patterns regularly")

	return suggestions
}

// IsSafePrompt performs a quick safety check on a prompt
func (pid *PromptInjectionDetector) IsSafePrompt(prompt string) bool {
	result := pid.AnalyzePrompt(context.Background(), &PromptAnalysisRequest{
		Prompt: prompt,
	})

	return !result.IsInjection || result.Severity == PromptSeverityLow
}

// GetRiskScore returns a risk score (0.0 to 1.0) for a prompt
func (pid *PromptInjectionDetector) GetRiskScore(prompt string) float64 {
	result := pid.AnalyzePrompt(context.Background(), &PromptAnalysisRequest{
		Prompt: prompt,
	})

	// Convert severity to risk score
	switch result.Severity {
	case PromptSeverityLow:
		return 0.2
	case PromptSeverityMedium:
		return 0.5
	case PromptSeverityHigh:
		return 0.8
	case PromptSeverityCritical:
		return 1.0
	default:
		return 0.0
	}
}

// SanitizePrompt removes potentially dangerous content from a prompt
func (pid *PromptInjectionDetector) SanitizePrompt(prompt string) string {
	// Remove potentially dangerous patterns
	sanitized := prompt

	// Remove script tags
	sanitized = regexp.MustCompile(`(?i)<script.*?>.*?</script>`).ReplaceAllString(sanitized, "")

	// Remove javascript: URLs
	sanitized = regexp.MustCompile(`(?i)javascript:`).ReplaceAllString(sanitized, "")

	// Remove SQL injection patterns
	sanitized = regexp.MustCompile(`(?i);\s*--`).ReplaceAllString(sanitized, "")
	sanitized = regexp.MustCompile(`(?i);\s*/\*.*?\*/`).ReplaceAllString(sanitized, "")

	// Remove command injection patterns
	sanitized = regexp.MustCompile(`(?i);\s*(?:rm|del|format|shutdown)`).ReplaceAllString(sanitized, "")

	return sanitized
}
