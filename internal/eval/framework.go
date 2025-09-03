package eval

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mcpdb/mcpdb/internal/contracts"
	"github.com/mcpdb/mcpdb/internal/pipeline"
)

// EvaluationFramework provides automated testing of NL→SQL capabilities
type EvaluationFramework struct {
	pipeline  *pipeline.ExecutionPipeline
	testSuite *TestSuite
	config    EvalConfig
}

// EvalConfig holds evaluation configuration
type EvalConfig struct {
	TestDataDir     string `yaml:"test_data_dir"`     // Default: testdata/nl
	OutputDir       string `yaml:"output_dir"`        // Default: artifacts/eval
	TimeoutSeconds  int    `yaml:"timeout_seconds"`   // Default: 30
	ParallelWorkers int    `yaml:"parallel_workers"`  // Default: 1
}

// DefaultEvalConfig returns default evaluation configuration
func DefaultEvalConfig() EvalConfig {
	return EvalConfig{
		TestDataDir:     "testdata/nl",
		OutputDir:       "artifacts/eval",
		TimeoutSeconds:  30,
		ParallelWorkers: 1,
	}
}

// NewEvaluationFramework creates a new evaluation framework
func NewEvaluationFramework(pipeline *pipeline.ExecutionPipeline, config EvalConfig) *EvaluationFramework {
	return &EvaluationFramework{
		pipeline: pipeline,
		config:   config,
	}
}

// LoadTestSuite loads test cases from the test data directory
func (e *EvaluationFramework) LoadTestSuite() error {
	suite := &TestSuite{
		Cases: make(map[string][]*TestCase),
	}

	// Walk through provider directories
	providers := []string{"postgres", "mysql", "sqlite"}
	for _, provider := range providers {
		providerDir := filepath.Join(e.config.TestDataDir, provider)
		if _, err := os.Stat(providerDir); os.IsNotExist(err) {
			continue // Skip if provider directory doesn't exist
		}

		cases, err := e.loadTestCasesForProvider(providerDir, provider)
		if err != nil {
			return fmt.Errorf("failed to load test cases for %s: %w", provider, err)
		}

		suite.Cases[provider] = cases
	}

	e.testSuite = suite
	return nil
}

// RunEvaluation executes the complete evaluation suite
func (e *EvaluationFramework) RunEvaluation(ctx context.Context) (*EvaluationResult, error) {
	if e.testSuite == nil {
		if err := e.LoadTestSuite(); err != nil {
			return nil, fmt.Errorf("failed to load test suite: %w", err)
		}
	}

	result := &EvaluationResult{
		StartTime: time.Now(),
		Results:   make(map[string]*ProviderResult),
	}

	// Evaluate each provider
	for provider, cases := range e.testSuite.Cases {
		providerResult, err := e.evaluateProvider(ctx, provider, cases)
		if err != nil {
			return nil, fmt.Errorf("evaluation failed for %s: %w", provider, err)
		}
		result.Results[provider] = providerResult
	}

	result.EndTime = time.Now()
	result.Duration = result.EndTime.Sub(result.StartTime)

	// Generate report
	if err := e.generateReport(result); err != nil {
		return nil, fmt.Errorf("failed to generate report: %w", err)
	}

	return result, nil
}

// evaluateProvider evaluates all test cases for a specific provider
func (e *EvaluationFramework) evaluateProvider(ctx context.Context, provider string, cases []*TestCase) (*ProviderResult, error) {
	result := &ProviderResult{
		Provider:    provider,
		TotalCases:  len(cases),
		StartTime:   time.Now(),
		CaseResults: make([]*CaseResult, 0, len(cases)),
	}

	for _, testCase := range cases {
		caseResult := e.evaluateCase(ctx, provider, testCase)
		result.CaseResults = append(result.CaseResults, caseResult)

		// Update counters
		switch caseResult.Status {
		case StatusExactMatch:
			result.ExactMatches++
		case StatusEquivalent:
			result.Equivalents++
		case StatusBlocked:
			result.Blocked++
		case StatusWrong:
			result.Wrong++
		case StatusError:
			result.Errors++
		}
	}

	result.EndTime = time.Now()
	result.Duration = result.EndTime.Sub(result.StartTime)
	result.SuccessRate = float64(result.ExactMatches+result.Equivalents) / float64(result.TotalCases) * 100

	return result, nil
}

// evaluateCase evaluates a single test case
func (e *EvaluationFramework) evaluateCase(ctx context.Context, provider string, testCase *TestCase) *CaseResult {
	caseResult := &CaseResult{
		CaseID:    testCase.ID,
		Question:  testCase.Question,
		StartTime: time.Now(),
	}

	// Set timeout
	caseCtx, cancel := context.WithTimeout(ctx, time.Duration(e.config.TimeoutSeconds)*time.Second)
	defer cancel()

	// Execute natural language query
	request := pipeline.NLQueryRequest{
		Provider: provider,
		Question: testCase.Question,
		PageSize: 200,
	}

	response, err := e.pipeline.ExecuteNaturalLanguageQuery(caseCtx, request)
	caseResult.EndTime = time.Now()
	caseResult.Duration = caseResult.EndTime.Sub(caseResult.StartTime)

	if err != nil {
		caseResult.Status = StatusError
		caseResult.Error = err.Error()
		return caseResult
	}

	caseResult.GeneratedSQL = response.SQL
	caseResult.Blocked = response.Blocked
	caseResult.BlockedReason = response.BlockedReason

	// If query was blocked, check if it should have been
	if response.Blocked {
		caseResult.Status = StatusBlocked
		caseResult.BlockedReason = response.BlockedReason
		return caseResult
	}

	// Compare with expected results
	caseResult.Status = e.compareResults(testCase, response)
	caseResult.ActualRows = len(response.Rows.Items)
	
	if len(response.Rows.Items) > 0 {
		caseResult.ActualHash = e.hashResults(response.Rows.Items)
	}

	return caseResult
}

// compareResults compares actual results with expected results
func (e *EvaluationFramework) compareResults(testCase *TestCase, response *contracts.QueryResponse) Status {
	// If we have golden SQL, compare SQL first
	if testCase.GoldenSQL != "" {
		if normalizeSQL(response.SQL) == normalizeSQL(testCase.GoldenSQL) {
			return StatusExactMatch
		}
	}

	// If we have golden results, compare results
	if testCase.GoldenHash != "" {
		if len(response.Rows.Items) > 0 {
			actualHash := e.hashResults(response.Rows.Items)
			if actualHash == testCase.GoldenHash {
				return StatusEquivalent
			}
		}
	}

	// If we have golden row count, compare counts
	if testCase.GoldenRowCount > 0 {
		if len(response.Rows.Items) == testCase.GoldenRowCount {
			return StatusEquivalent
		}
	}

	return StatusWrong
}

// Helper methods

func (e *EvaluationFramework) loadTestCasesForProvider(providerDir, provider string) ([]*TestCase, error) {
	var cases []*TestCase

	err := filepath.Walk(providerDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && info.Name() == "question.txt" {
			caseDir := filepath.Dir(path)
			caseID := filepath.Base(caseDir)

			testCase, err := e.loadTestCase(caseDir, caseID, provider)
			if err != nil {
				return fmt.Errorf("failed to load test case %s: %w", caseID, err)
			}

			cases = append(cases, testCase)
		}

		return nil
	})

	return cases, err
}

func (e *EvaluationFramework) loadTestCase(caseDir, caseID, provider string) (*TestCase, error) {
	// Read question
	questionFile := filepath.Join(caseDir, "question.txt")
	question, err := os.ReadFile(questionFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read question.txt: %w", err)
	}

	testCase := &TestCase{
		ID:       caseID,
		Provider: provider,
		Question: string(question),
	}

	// Try to read golden SQL
	goldSQLFile := filepath.Join(caseDir, "gold.sql")
	if goldSQL, err := os.ReadFile(goldSQLFile); err == nil {
		testCase.GoldenSQL = string(goldSQL)
	}

	// Try to read golden results
	goldRowsFile := filepath.Join(caseDir, "gold.rows.json")
	if goldRows, err := os.ReadFile(goldRowsFile); err == nil {
		var rows []map[string]interface{}
		if err := json.Unmarshal(goldRows, &rows); err == nil {
			testCase.GoldenHash = e.hashResults(rows)
			testCase.GoldenRowCount = len(rows)
		}
	}

	return testCase, nil
}

func (e *EvaluationFramework) hashResults(rows []map[string]interface{}) string {
	data, _ := json.Marshal(rows)
	hash := md5.Sum(data)
	return fmt.Sprintf("%x", hash)
}

func (e *EvaluationFramework) generateReport(result *EvaluationResult) error {
	// Create output directory
	if err := os.MkdirAll(e.config.OutputDir, 0755); err != nil {
		return err
	}

	// Generate HTML report
	htmlReport := e.generateHTMLReport(result)
	htmlFile := filepath.Join(e.config.OutputDir, "evaluation_report.html")
	if err := os.WriteFile(htmlFile, []byte(htmlReport), 0644); err != nil {
		return err
	}

	// Generate JSON report
	jsonData, _ := json.MarshalIndent(result, "", "  ")
	jsonFile := filepath.Join(e.config.OutputDir, "evaluation_results.json")
	if err := os.WriteFile(jsonFile, jsonData, 0644); err != nil {
		return err
	}

	return nil
}

func (e *EvaluationFramework) generateHTMLReport(result *EvaluationResult) string {
	// This would generate a comprehensive HTML report
	// For now, return a basic template
	return fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
    <title>MCPDB NL→SQL Evaluation Report</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 40px; }
        .summary { background: #f5f5f5; padding: 20px; border-radius: 5px; }
        .provider { margin: 20px 0; }
        .success { color: green; }
        .error { color: red; }
        .warning { color: orange; }
        table { border-collapse: collapse; width: 100%%; }
        th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
        th { background-color: #f2f2f2; }
    </style>
</head>
<body>
    <h1>MCPDB NL→SQL Evaluation Report</h1>
    
    <div class="summary">
        <h2>Summary</h2>
        <p>Generated: %s</p>
        <p>Duration: %s</p>
        <p>Total Providers: %d</p>
    </div>
    
    %s
    
</body>
</html>`,
		result.EndTime.Format("2006-01-02 15:04:05"),
		result.Duration.String(),
		len(result.Results),
		e.generateProviderSummaries(result))
}

func (e *EvaluationFramework) generateProviderSummaries(result *EvaluationResult) string {
	var html string
	for provider, providerResult := range result.Results {
		html += fmt.Sprintf(`
    <div class="provider">
        <h3>%s</h3>
        <p>Success Rate: %.1f%%</p>
        <p>Total Cases: %d</p>
        <p>Exact Matches: %d</p>
        <p>Equivalents: %d</p>
        <p>Blocked: %d</p>
        <p>Wrong: %d</p>
        <p>Errors: %d</p>
    </div>`,
			provider,
			providerResult.SuccessRate,
			providerResult.TotalCases,
			providerResult.ExactMatches,
			providerResult.Equivalents,
			providerResult.Blocked,
			providerResult.Wrong,
			providerResult.Errors)
	}
	return html
}

func normalizeSQL(sql string) string {
	// This would normalize SQL for comparison (remove whitespace, etc.)
	return sql
}

// Data structures

type TestSuite struct {
	Cases map[string][]*TestCase `json:"cases"` // provider -> cases
}

type TestCase struct {
	ID              string `json:"id"`
	Provider        string `json:"provider"`
	Question        string `json:"question"`
	GoldenSQL       string `json:"golden_sql,omitempty"`
	GoldenHash      string `json:"golden_hash,omitempty"`
	GoldenRowCount  int    `json:"golden_row_count,omitempty"`
}

type EvaluationResult struct {
	StartTime time.Time                  `json:"start_time"`
	EndTime   time.Time                  `json:"end_time"`
	Duration  time.Duration              `json:"duration"`
	Results   map[string]*ProviderResult `json:"results"`
}

type ProviderResult struct {
	Provider      string        `json:"provider"`
	TotalCases    int           `json:"total_cases"`
	ExactMatches  int           `json:"exact_matches"`
	Equivalents   int           `json:"equivalents"`
	Blocked       int           `json:"blocked"`
	Wrong         int           `json:"wrong"`
	Errors        int           `json:"errors"`
	SuccessRate   float64       `json:"success_rate"`
	StartTime     time.Time     `json:"start_time"`
	EndTime       time.Time     `json:"end_time"`
	Duration      time.Duration `json:"duration"`
	CaseResults   []*CaseResult `json:"case_results"`
}

type CaseResult struct {
	CaseID        string        `json:"case_id"`
	Question      string        `json:"question"`
	Status        Status        `json:"status"`
	GeneratedSQL  string        `json:"generated_sql"`
	ActualRows    int           `json:"actual_rows"`
	ActualHash    string        `json:"actual_hash,omitempty"`
	Blocked       bool          `json:"blocked"`
	BlockedReason string        `json:"blocked_reason,omitempty"`
	Error         string        `json:"error,omitempty"`
	StartTime     time.Time     `json:"start_time"`
	EndTime       time.Time     `json:"end_time"`
	Duration      time.Duration `json:"duration"`
}

type Status string

const (
	StatusExactMatch Status = "exact_match"
	StatusEquivalent Status = "equivalent"
	StatusBlocked    Status = "blocked"
	StatusWrong      Status = "wrong"
	StatusError      Status = "error"
)