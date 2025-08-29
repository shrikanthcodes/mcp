package benchmark

import (
	"context"
	"encoding/base64"
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// PerformanceTestSuite provides comprehensive performance testing
type PerformanceTestSuite struct {
	testQueries   []TestQuery
	testUsers     []TestUser
	testProviders []TestProvider
	metrics       *PerformanceMetrics
	loadGenerator *LoadGenerator
}

// TestQuery represents a query for performance testing
type TestQuery struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Provider         string          `json:"provider"`
	Query            string          `json:"query"`
	ExpectedDuration time.Duration   `json:"expected_duration"`
	Complexity       QueryComplexity `json:"complexity"`
}

// QueryComplexity defines query complexity levels
type QueryComplexity string

const (
	ComplexitySimple   QueryComplexity = "simple"
	ComplexityModerate QueryComplexity = "moderate"
	ComplexityComplex  QueryComplexity = "complex"
	ComplexityHeavy    QueryComplexity = "heavy"
)

// TestUser represents a test user for load testing
type TestUser struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Token    string `json:"token"`
	Role     string `json:"role"`
}

// TestProvider represents a test database provider
type TestProvider struct {
	Name         string        `json:"name"`
	Type         string        `json:"type"`
	MaxConns     int           `json:"max_connections"`
	ResponseTime time.Duration `json:"avg_response_time"`
}

// PerformanceMetrics tracks comprehensive performance data
type PerformanceMetrics struct {
	StartTime           time.Time                  `json:"start_time"`
	EndTime             time.Time                  `json:"end_time"`
	TotalRequests       int64                      `json:"total_requests"`
	SuccessfulRequests  int64                      `json:"successful_requests"`
	FailedRequests      int64                      `json:"failed_requests"`
	TotalDuration       time.Duration              `json:"total_duration"`
	AverageResponseTime time.Duration              `json:"average_response_time"`
	MinResponseTime     time.Duration              `json:"min_response_time"`
	MaxResponseTime     time.Duration              `json:"max_response_time"`
	P50ResponseTime     time.Duration              `json:"p50_response_time"`
	P90ResponseTime     time.Duration              `json:"p90_response_time"`
	P95ResponseTime     time.Duration              `json:"p95_response_time"`
	P99ResponseTime     time.Duration              `json:"p99_response_time"`
	RequestsPerSecond   float64                    `json:"requests_per_second"`
	ThroughputMBPS      float64                    `json:"throughput_mbps"`
	ErrorRate           float64                    `json:"error_rate"`
	CacheHitRate        float64                    `json:"cache_hit_rate"`
	ConcurrentUsers     int                        `json:"concurrent_users"`
	PeakMemoryMB        int64                      `json:"peak_memory_mb"`
	CPUUsagePercent     float64                    `json:"cpu_usage_percent"`
	ResponseTimes       []time.Duration            `json:"-"` // Not exported in JSON
	ErrorsByType        map[string]int64           `json:"errors_by_type"`
	QueryMetrics        map[string]QueryMetrics    `json:"query_metrics"`
	ProviderMetrics     map[string]ProviderMetrics `json:"provider_metrics"`
}

// QueryMetrics tracks performance for specific query types
type QueryMetrics struct {
	QueryType       string        `json:"query_type"`
	TotalExecutions int64         `json:"total_executions"`
	SuccessfulExecs int64         `json:"successful_executions"`
	AverageTime     time.Duration `json:"average_time"`
	MinTime         time.Duration `json:"min_time"`
	MaxTime         time.Duration `json:"max_time"`
	RowsReturned    int64         `json:"total_rows_returned"`
	CacheHits       int64         `json:"cache_hits"`
}

// ProviderMetrics tracks performance for specific providers
type ProviderMetrics struct {
	ProviderName        string        `json:"provider_name"`
	TotalQueries        int64         `json:"total_queries"`
	SuccessfulQueries   int64         `json:"successful_queries"`
	AverageTime         time.Duration `json:"average_time"`
	ConnectionPoolUsage float64       `json:"connection_pool_usage"`
	ActiveConnections   int           `json:"active_connections"`
}

// LoadGenerator manages concurrent load testing
type LoadGenerator struct {
	maxConcurrency   int
	requestRate      int // requests per second
	testDuration     time.Duration
	rampUpDuration   time.Duration
	rampDownDuration time.Duration
	activeWorkers    int64
	requestCount     int64
	errorCount       int64
	mu               sync.RWMutex
}

// LoadTestConfig configures load testing parameters
type LoadTestConfig struct {
	MaxConcurrency   int           `yaml:"max_concurrency"`
	RequestRate      int           `yaml:"request_rate"`
	TestDuration     time.Duration `yaml:"test_duration"`
	RampUpDuration   time.Duration `yaml:"ramp_up_duration"`
	RampDownDuration time.Duration `yaml:"ramp_down_duration"`
	QueryMix         []QueryMix    `yaml:"query_mix"`
}

// QueryMix defines the distribution of query types in load testing
type QueryMix struct {
	QueryType  string  `yaml:"query_type"`
	Percentage float64 `yaml:"percentage"`
	Provider   string  `yaml:"provider"`
}

// NewPerformanceTestSuite creates a new performance test suite
func NewPerformanceTestSuite() *PerformanceTestSuite {
	return &PerformanceTestSuite{
		testQueries:   generateTestQueries(),
		testUsers:     generateTestUsers(100),
		testProviders: generateTestProviders(),
		metrics: &PerformanceMetrics{
			ErrorsByType:    make(map[string]int64),
			QueryMetrics:    make(map[string]QueryMetrics),
			ProviderMetrics: make(map[string]ProviderMetrics),
			ResponseTimes:   make([]time.Duration, 0, 100000),
		},
		loadGenerator: &LoadGenerator{},
	}
}

// generateTestQueries creates a comprehensive set of test queries
func generateTestQueries() []TestQuery {
	return []TestQuery{
		{
			ID:               "simple_select",
			Name:             "Simple SELECT",
			Provider:         "test-postgres",
			Query:            "SELECT COUNT(*) FROM users",
			ExpectedDuration: 50 * time.Millisecond,
			Complexity:       ComplexitySimple,
		},
		{
			ID:               "filtered_select",
			Name:             "Filtered SELECT",
			Provider:         "test-postgres",
			Query:            "SELECT * FROM users WHERE created_at > NOW() - INTERVAL '1 day'",
			ExpectedDuration: 100 * time.Millisecond,
			Complexity:       ComplexityModerate,
		},
		{
			ID:               "join_query",
			Name:             "JOIN Query",
			Provider:         "test-postgres",
			Query:            "SELECT u.*, p.name FROM users u JOIN profiles p ON u.id = p.user_id",
			ExpectedDuration: 200 * time.Millisecond,
			Complexity:       ComplexityComplex,
		},
		{
			ID:               "aggregate_query",
			Name:             "Aggregate Query",
			Provider:         "test-postgres",
			Query:            "SELECT DATE(created_at), COUNT(*) FROM orders GROUP BY DATE(created_at) ORDER BY DATE(created_at)",
			ExpectedDuration: 300 * time.Millisecond,
			Complexity:       ComplexityComplex,
		},
		{
			ID:               "heavy_analytics",
			Name:             "Heavy Analytics",
			Provider:         "test-postgres",
			Query:            "SELECT user_id, COUNT(*), AVG(amount), SUM(amount) FROM orders WHERE created_at > NOW() - INTERVAL '30 days' GROUP BY user_id HAVING COUNT(*) > 5",
			ExpectedDuration: 500 * time.Millisecond,
			Complexity:       ComplexityHeavy,
		},
		{
			ID:               "mongodb_aggregate",
			Name:             "MongoDB Aggregation",
			Provider:         "test-mongodb",
			Query:            `db.events.aggregate([{"$match": {"timestamp": {"$gte": ISODate("2024-01-01")}}}, {"$group": {"_id": "$event_type", "count": {"$sum": 1}}}])`,
			ExpectedDuration: 150 * time.Millisecond,
			Complexity:       ComplexityModerate,
		},
		{
			ID:               "bigquery_analytics",
			Name:             "BigQuery Analytics",
			Provider:         "test-bigquery",
			Query:            "SELECT DATE(created_at) as date, COUNT(*) as events, COUNT(DISTINCT user_id) as unique_users FROM `project.dataset.events` WHERE DATE(created_at) >= DATE_SUB(CURRENT_DATE(), INTERVAL 7 DAY) GROUP BY date ORDER BY date",
			ExpectedDuration: 800 * time.Millisecond,
			Complexity:       ComplexityHeavy,
		},
	}
}

// generateTestUsers creates test users for load testing
func generateTestUsers(count int) []TestUser {
	users := make([]TestUser, count)
	for i := 0; i < count; i++ {
		users[i] = TestUser{
			ID:       fmt.Sprintf("user_%d", i+1),
			Username: fmt.Sprintf("testuser_%d", i+1),
			Token:    generateRandomToken(),
			Role:     "user",
		}
	}
	return users
}

// generateTestProviders creates test provider configurations
func generateTestProviders() []TestProvider {
	return []TestProvider{
		{
			Name:         "test-postgres",
			Type:         "postgresql",
			MaxConns:     50,
			ResponseTime: 75 * time.Millisecond,
		},
		{
			Name:         "test-mysql",
			Type:         "mysql",
			MaxConns:     40,
			ResponseTime: 85 * time.Millisecond,
		},
		{
			Name:         "test-mongodb",
			Type:         "mongodb",
			MaxConns:     30,
			ResponseTime: 120 * time.Millisecond,
		},
		{
			Name:         "test-bigquery",
			Type:         "bigquery",
			MaxConns:     10,
			ResponseTime: 650 * time.Millisecond,
		},
	}
}

// Benchmark Tests

func BenchmarkSimpleQueries(b *testing.B) {
	suite := NewPerformanceTestSuite()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		query := suite.testQueries[0] // Simple SELECT
		result := executeTestQuery(query)

		if !result.Success {
			b.Errorf("Query failed: %v", result.Error)
		}
	}

	b.StopTimer()

	// Calculate and report custom metrics
	avgDuration := time.Duration(b.Elapsed().Nanoseconds() / int64(b.N))
	b.ReportMetric(float64(avgDuration.Nanoseconds())/1000000, "ms/op")
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "qps")
}

func BenchmarkComplexQueries(b *testing.B) {
	suite := NewPerformanceTestSuite()

	// Use complex queries
	complexQueries := make([]TestQuery, 0)
	for _, query := range suite.testQueries {
		if query.Complexity == ComplexityComplex || query.Complexity == ComplexityHeavy {
			complexQueries = append(complexQueries, query)
		}
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		query := complexQueries[i%len(complexQueries)]
		result := executeTestQuery(query)

		if !result.Success {
			b.Errorf("Complex query failed: %v", result.Error)
		}
	}
}

func BenchmarkConcurrentQueries(b *testing.B) {
	suite := NewPerformanceTestSuite()
	concurrency := 10

	b.ResetTimer()
	b.SetParallelism(concurrency)

	b.RunParallel(func(pb *testing.PB) {
		queryIndex := 0
		for pb.Next() {
			query := suite.testQueries[queryIndex%len(suite.testQueries)]
			result := executeTestQuery(query)

			if !result.Success {
				b.Errorf("Concurrent query failed: %v", result.Error)
			}

			queryIndex++
		}
	})
}

func BenchmarkAuthenticationFlow(b *testing.B) {
	suite := NewPerformanceTestSuite()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		// Simulate login
		loginResult := simulateLogin(suite.testUsers[i%len(suite.testUsers)])
		if !loginResult.Success {
			b.Errorf("Login failed: %v", loginResult.Error)
		}

		// Simulate token validation
		tokenResult := simulateTokenValidation(loginResult.Token)
		if !tokenResult.Success {
			b.Errorf("Token validation failed: %v", tokenResult.Error)
		}
	}
}

func BenchmarkCachePerformance(b *testing.B) {
	// Test cache hit/miss performance
	cacheHitRatio := 0.8 // 80% cache hit rate

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		if rand.Float64() < cacheHitRatio {
			// Cache hit - should be very fast
			result := simulateCacheHit()
			if result.Duration > 5*time.Millisecond {
				b.Errorf("Cache hit too slow: %v", result.Duration)
			}
		} else {
			// Cache miss - execute actual query
			query := TestQuery{
				Query:    "SELECT * FROM users LIMIT 10",
				Provider: "test-postgres",
			}
			result := executeTestQuery(query)
			if !result.Success {
				b.Errorf("Cache miss query failed: %v", result.Error)
			}
		}
	}
}

// Load Testing Functions

func (suite *PerformanceTestSuite) RunLoadTest(config LoadTestConfig) (*PerformanceMetrics, error) {
	suite.loadGenerator = &LoadGenerator{
		maxConcurrency:   config.MaxConcurrency,
		requestRate:      config.RequestRate,
		testDuration:     config.TestDuration,
		rampUpDuration:   config.RampUpDuration,
		rampDownDuration: config.RampDownDuration,
	}

	suite.metrics.StartTime = time.Now()

	ctx, cancel := context.WithTimeout(context.Background(), config.TestDuration)
	defer cancel()

	// Start load generation
	err := suite.generateLoad(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("load generation failed: %w", err)
	}

	suite.metrics.EndTime = time.Now()
	suite.metrics.TotalDuration = suite.metrics.EndTime.Sub(suite.metrics.StartTime)

	// Calculate final metrics
	suite.calculateMetrics()

	return suite.metrics, nil
}

func (suite *PerformanceTestSuite) generateLoad(ctx context.Context, config LoadTestConfig) error {
	var wg sync.WaitGroup
	requestChan := make(chan TestRequest, config.MaxConcurrency*2)

	// Start worker goroutines
	for i := 0; i < config.MaxConcurrency; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			suite.worker(ctx, workerID, requestChan)
		}(i)
	}

	// Start request generator
	go suite.requestGenerator(ctx, config, requestChan)

	// Wait for context cancellation
	<-ctx.Done()
	close(requestChan)

	// Wait for all workers to finish
	wg.Wait()

	return nil
}

func (suite *PerformanceTestSuite) requestGenerator(ctx context.Context, config LoadTestConfig, requestChan chan<- TestRequest) {
	ticker := time.NewTicker(time.Second / time.Duration(config.RequestRate))
	defer ticker.Stop()

	requestID := int64(0)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Select query based on mix
			query := suite.selectQueryFromMix(config.QueryMix)
			user := suite.testUsers[rand.Intn(len(suite.testUsers))]

			request := TestRequest{
				ID:        atomic.AddInt64(&requestID, 1),
				Query:     query,
				User:      user,
				Timestamp: time.Now(),
			}

			select {
			case requestChan <- request:
			default:
				// Channel full, drop request
				atomic.AddInt64(&suite.loadGenerator.errorCount, 1)
			}
		}
	}
}

func (suite *PerformanceTestSuite) worker(ctx context.Context, workerID int, requestChan <-chan TestRequest) {
	atomic.AddInt64(&suite.loadGenerator.activeWorkers, 1)
	defer atomic.AddInt64(&suite.loadGenerator.activeWorkers, -1)

	for {
		select {
		case <-ctx.Done():
			return
		case request, ok := <-requestChan:
			if !ok {
				return
			}

			suite.processRequest(request)
		}
	}
}

func (suite *PerformanceTestSuite) processRequest(request TestRequest) {
	startTime := time.Now()

	// Execute the query
	result := executeTestQuery(request.Query)

	duration := time.Since(startTime)

	// Update metrics
	suite.updateMetrics(request, result, duration)
}

func (suite *PerformanceTestSuite) updateMetrics(request TestRequest, result QueryResult, duration time.Duration) {
	suite.metrics.ResponseTimes = append(suite.metrics.ResponseTimes, duration)

	atomic.AddInt64(&suite.metrics.TotalRequests, 1)

	if result.Success {
		atomic.AddInt64(&suite.metrics.SuccessfulRequests, 1)

		// Update query-specific metrics
		suite.updateQueryMetrics(request.Query.ID, duration, result)

		// Update provider-specific metrics
		suite.updateProviderMetrics(request.Query.Provider, duration, result)
	} else {
		atomic.AddInt64(&suite.metrics.FailedRequests, 1)

		// Update error metrics
		errorType := classifyError(result.Error)
		suite.metrics.ErrorsByType[errorType]++
	}
}

func (suite *PerformanceTestSuite) updateQueryMetrics(queryID string, duration time.Duration, result QueryResult) {
	// This would update query-specific metrics in a thread-safe way
	// Simplified for example
}

func (suite *PerformanceTestSuite) updateProviderMetrics(provider string, duration time.Duration, result QueryResult) {
	// This would update provider-specific metrics in a thread-safe way
	// Simplified for example
}

func (suite *PerformanceTestSuite) calculateMetrics() {
	if len(suite.metrics.ResponseTimes) == 0 {
		return
	}

	// Sort response times for percentile calculations
	times := make([]time.Duration, len(suite.metrics.ResponseTimes))
	copy(times, suite.metrics.ResponseTimes)

	// Sort using a simple sorting algorithm
	for i := 0; i < len(times); i++ {
		for j := i + 1; j < len(times); j++ {
			if times[i] > times[j] {
				times[i], times[j] = times[j], times[i]
			}
		}
	}

	suite.metrics.MinResponseTime = times[0]
	suite.metrics.MaxResponseTime = times[len(times)-1]

	// Calculate percentiles
	suite.metrics.P50ResponseTime = times[len(times)*50/100]
	suite.metrics.P90ResponseTime = times[len(times)*90/100]
	suite.metrics.P95ResponseTime = times[len(times)*95/100]
	suite.metrics.P99ResponseTime = times[len(times)*99/100]

	// Calculate average
	var totalDuration time.Duration
	for _, duration := range times {
		totalDuration += duration
	}
	suite.metrics.AverageResponseTime = totalDuration / time.Duration(len(times))

	// Calculate RPS
	suite.metrics.RequestsPerSecond = float64(suite.metrics.TotalRequests) / suite.metrics.TotalDuration.Seconds()

	// Calculate error rate
	suite.metrics.ErrorRate = float64(suite.metrics.FailedRequests) / float64(suite.metrics.TotalRequests)
}

func (suite *PerformanceTestSuite) selectQueryFromMix(queryMix []QueryMix) TestQuery {
	// Simple random selection based on percentages
	r := rand.Float64() * 100
	cumulative := 0.0

	for _, mix := range queryMix {
		cumulative += mix.Percentage
		if r <= cumulative {
			// Find matching query
			for _, query := range suite.testQueries {
				if query.ID == mix.QueryType {
					return query
				}
			}
		}
	}

	// Fallback to first query
	return suite.testQueries[0]
}

// Stress Testing

func (suite *PerformanceTestSuite) RunStressTest(config StressTestConfig) (*StressTestResults, error) {
	results := &StressTestResults{
		StartTime: time.Now(),
		Phases:    make([]StressPhaseResult, len(config.Phases)),
	}

	for i, phase := range config.Phases {
		fmt.Printf("Running stress test phase %d: %s\n", i+1, phase.Name)

		phaseResult, err := suite.runStressPhase(phase)
		if err != nil {
			return nil, fmt.Errorf("stress phase %d failed: %w", i+1, err)
		}

		results.Phases[i] = *phaseResult

		// Check if system is still responsive
		if phaseResult.ErrorRate > phase.MaxErrorRate {
			fmt.Printf("Error rate %f exceeds threshold %f, stopping stress test\n",
				phaseResult.ErrorRate, phase.MaxErrorRate)
			break
		}

		// Wait between phases if configured
		if phase.CooldownDuration > 0 {
			time.Sleep(phase.CooldownDuration)
		}
	}

	results.EndTime = time.Now()
	results.TotalDuration = results.EndTime.Sub(results.StartTime)

	return results, nil
}

// Utility Types and Functions

type TestRequest struct {
	ID        int64     `json:"id"`
	Query     TestQuery `json:"query"`
	User      TestUser  `json:"user"`
	Timestamp time.Time `json:"timestamp"`
}

type QueryResult struct {
	Success      bool          `json:"success"`
	Duration     time.Duration `json:"duration"`
	RowsReturned int64         `json:"rows_returned"`
	CacheHit     bool          `json:"cache_hit"`
	Error        error         `json:"error,omitempty"`
}

type LoginResult struct {
	Success bool   `json:"success"`
	Token   string `json:"token"`
	Error   error  `json:"error,omitempty"`
}

type TokenValidationResult struct {
	Success bool  `json:"success"`
	Error   error `json:"error,omitempty"`
}

type CacheResult struct {
	Duration time.Duration `json:"duration"`
	Hit      bool          `json:"hit"`
}

type StressTestConfig struct {
	Phases []StressPhase `yaml:"phases"`
}

type StressPhase struct {
	Name              string        `yaml:"name"`
	Duration          time.Duration `yaml:"duration"`
	ConcurrentUsers   int           `yaml:"concurrent_users"`
	RequestsPerSecond int           `yaml:"requests_per_second"`
	MaxErrorRate      float64       `yaml:"max_error_rate"`
	CooldownDuration  time.Duration `yaml:"cooldown_duration"`
}

type StressTestResults struct {
	StartTime     time.Time           `json:"start_time"`
	EndTime       time.Time           `json:"end_time"`
	TotalDuration time.Duration       `json:"total_duration"`
	Phases        []StressPhaseResult `json:"phases"`
}

type StressPhaseResult struct {
	PhaseName           string        `json:"phase_name"`
	Duration            time.Duration `json:"duration"`
	TotalRequests       int64         `json:"total_requests"`
	SuccessfulRequests  int64         `json:"successful_requests"`
	ErrorRate           float64       `json:"error_rate"`
	AverageResponseTime time.Duration `json:"average_response_time"`
	MaxResponseTime     time.Duration `json:"max_response_time"`
	ThroughputRPS       float64       `json:"throughput_rps"`
	SystemStable        bool          `json:"system_stable"`
}

// Mock implementations for testing

func executeTestQuery(query TestQuery) QueryResult {
	// Simulate query execution with random delays
	baseDelay := query.ExpectedDuration
	jitter := time.Duration(rand.Intn(int(baseDelay / 4))) // Up to 25% jitter
	actualDelay := baseDelay + jitter

	time.Sleep(actualDelay)

	// Simulate occasional failures
	if rand.Float64() < 0.02 { // 2% failure rate
		return QueryResult{
			Success:  false,
			Duration: actualDelay,
			Error:    fmt.Errorf("simulated query failure"),
		}
	}

	return QueryResult{
		Success:      true,
		Duration:     actualDelay,
		RowsReturned: int64(rand.Intn(1000) + 1),
		CacheHit:     rand.Float64() < 0.3, // 30% cache hit rate
	}
}

func simulateLogin(user TestUser) LoginResult {
	// Simulate login processing time
	time.Sleep(time.Duration(rand.Intn(50)+10) * time.Millisecond)

	if rand.Float64() < 0.01 { // 1% login failure rate
		return LoginResult{
			Success: false,
			Error:   fmt.Errorf("simulated login failure"),
		}
	}

	return LoginResult{
		Success: true,
		Token:   generateRandomToken(),
	}
}

func simulateTokenValidation(token string) TokenValidationResult {
	// Simulate token validation time
	time.Sleep(time.Duration(rand.Intn(10)+1) * time.Millisecond)

	return TokenValidationResult{
		Success: true,
	}
}

func simulateCacheHit() CacheResult {
	// Cache hits should be very fast
	delay := time.Duration(rand.Intn(3)+1) * time.Millisecond
	time.Sleep(delay)

	return CacheResult{
		Duration: delay,
		Hit:      true,
	}
}

func (suite *PerformanceTestSuite) runStressPhase(phase StressPhase) (*StressPhaseResult, error) {
	// Simplified implementation
	result := &StressPhaseResult{
		PhaseName: phase.Name,
		Duration:  phase.Duration,
	}

	// Simulate stress test execution
	time.Sleep(100 * time.Millisecond) // Simulate test execution

	result.TotalRequests = int64(phase.RequestsPerSecond) * int64(phase.Duration.Seconds())
	result.SuccessfulRequests = int64(float64(result.TotalRequests) * 0.95) // 95% success rate
	result.ErrorRate = 1.0 - (float64(result.SuccessfulRequests) / float64(result.TotalRequests))
	result.AverageResponseTime = 120 * time.Millisecond
	result.MaxResponseTime = 500 * time.Millisecond
	result.ThroughputRPS = float64(result.TotalRequests) / phase.Duration.Seconds()
	result.SystemStable = result.ErrorRate <= phase.MaxErrorRate

	return result, nil
}

func generateRandomToken() string {
	bytes := make([]byte, 32)
	rand.Read(bytes)
	return base64.URLEncoding.EncodeToString(bytes)
}

func classifyError(err error) string {
	if err == nil {
		return "unknown"
	}

	errStr := err.Error()
	switch {
	case contains(errStr, "timeout"):
		return "timeout"
	case contains(errStr, "connection"):
		return "connection"
	case contains(errStr, "syntax"):
		return "syntax"
	case contains(errStr, "permission"):
		return "permission"
	default:
		return "other"
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || (len(substr) > 0 && contains(s[1:], substr)))
}

// Performance Test Configurations

func DefaultLoadTestConfig() LoadTestConfig {
	return LoadTestConfig{
		MaxConcurrency:   50,
		RequestRate:      100,
		TestDuration:     5 * time.Minute,
		RampUpDuration:   30 * time.Second,
		RampDownDuration: 30 * time.Second,
		QueryMix: []QueryMix{
			{QueryType: "simple_select", Percentage: 40.0, Provider: "test-postgres"},
			{QueryType: "filtered_select", Percentage: 30.0, Provider: "test-postgres"},
			{QueryType: "join_query", Percentage: 20.0, Provider: "test-postgres"},
			{QueryType: "aggregate_query", Percentage: 10.0, Provider: "test-postgres"},
		},
	}
}

func DefaultStressTestConfig() StressTestConfig {
	return StressTestConfig{
		Phases: []StressPhase{
			{
				Name:              "Warmup",
				Duration:          2 * time.Minute,
				ConcurrentUsers:   10,
				RequestsPerSecond: 50,
				MaxErrorRate:      0.05,
				CooldownDuration:  30 * time.Second,
			},
			{
				Name:              "Normal Load",
				Duration:          5 * time.Minute,
				ConcurrentUsers:   50,
				RequestsPerSecond: 200,
				MaxErrorRate:      0.02,
				CooldownDuration:  30 * time.Second,
			},
			{
				Name:              "Peak Load",
				Duration:          3 * time.Minute,
				ConcurrentUsers:   100,
				RequestsPerSecond: 500,
				MaxErrorRate:      0.10,
				CooldownDuration:  1 * time.Minute,
			},
			{
				Name:              "Stress Load",
				Duration:          2 * time.Minute,
				ConcurrentUsers:   200,
				RequestsPerSecond: 1000,
				MaxErrorRate:      0.20,
				CooldownDuration:  2 * time.Minute,
			},
		},
	}
}
