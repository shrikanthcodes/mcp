package test

import (
	"context"
	"testing"
	"time"

	"github.com/mcpdb/mcpdb/internal/auth"
	"github.com/mcpdb/mcpdb/internal/billing"
	"github.com/mcpdb/mcpdb/internal/cloud"
	"github.com/mcpdb/mcpdb/internal/database"
	"github.com/mcpdb/mcpdb/web"
)

// TestSuite provides comprehensive testing for all MCPDB components
type TestSuite struct {
	databaseManager *database.DatabaseManager
	authManager     *auth.AuthManager
	billingManager  *billing.BillingManager
	cloudService    *cloud.CloudService
	webServer       *web.WebServer
	testProviders   map[string]database.DatabaseProvider
	testUsers       []*auth.User
	testContext     context.Context
}

// NewTestSuite creates a new comprehensive test suite
func NewTestSuite() *TestSuite {
	ctx := context.Background()

	// Create test stores
	userStore := auth.NewMemoryUserStore()
	sessionStore := auth.NewMemorySessionStore()
	subscriptionStore := billing.NewMemorySubscriptionStore()
	invoiceStore := billing.NewMemoryInvoiceStore()
	paymentStore := billing.NewMemoryPaymentStore()

	// Create managers
	authConfig := auth.DefaultAuthConfig()
	authManager := auth.NewAuthManager(authConfig, userStore, sessionStore)

	billingConfig := billing.DefaultBillingConfig()
	billingManager := billing.NewBillingManager(billingConfig, subscriptionStore, invoiceStore, paymentStore, userStore)

	databaseManager := database.NewDatabaseManager()

	cloudConfig := cloud.DefaultCloudServiceConfig()
	cloudService := cloud.NewCloudService(cloudConfig)

	webConfig := web.DefaultWebServerConfig()
	webServer := web.NewWebServer(webConfig, databaseManager, cloudService)

	return &TestSuite{
		databaseManager: databaseManager,
		authManager:     authManager,
		billingManager:  billingManager,
		cloudService:    cloudService,
		webServer:       webServer,
		testProviders:   make(map[string]database.DatabaseProvider),
		testUsers:       []*auth.User{},
		testContext:     ctx,
	}
}

// SetUp initializes test data and configurations
func (ts *TestSuite) SetUp(t *testing.T) {
	t.Helper()

	// Create test users
	ts.createTestUsers(t)

	// Set up test database providers
	ts.setupTestProviders(t)

	// Initialize cloud services
	if err := ts.cloudService.Initialize(); err != nil {
		t.Fatalf("Failed to initialize cloud service: %v", err)
	}
}

// TearDown cleans up test resources
func (ts *TestSuite) TearDown(t *testing.T) {
	t.Helper()

	// Clean up cloud services
	if err := ts.cloudService.Stop(); err != nil {
		t.Logf("Warning: Failed to stop cloud service: %v", err)
	}

	// Clean up database connections
	if err := ts.databaseManager.DisconnectAll(); err != nil {
		t.Logf("Warning: Failed to disconnect from databases: %v", err)
	}
}

// createTestUsers creates test users for authentication testing
func (ts *TestSuite) createTestUsers(t *testing.T) {
	testUsers := []auth.RegisterRequest{
		{
			Username:  "test_admin",
			Email:     "admin@test.mcpdb.local",
			Password:  "admin_password_123",
			FirstName: "Test",
			LastName:  "Admin",
		},
		{
			Username:  "test_user",
			Email:     "user@test.mcpdb.local",
			Password:  "user_password_123",
			FirstName: "Test",
			LastName:  "User",
		},
		{
			Username:  "test_manager",
			Email:     "manager@test.mcpdb.local",
			Password:  "manager_password_123",
			FirstName: "Test",
			LastName:  "Manager",
		},
	}

	for i, req := range testUsers {
		user, err := ts.authManager.Register(ts.testContext, req)
		if err != nil {
			t.Fatalf("Failed to create test user %s: %v", req.Username, err)
		}

		// Set appropriate roles
		switch i {
		case 0:
			user.Role = auth.RoleAdmin
		case 1:
			user.Role = auth.RoleUser
		case 2:
			user.Role = auth.RoleManager
		}

		ts.testUsers = append(ts.testUsers, user)
	}
}

// setupTestProviders sets up test database providers
func (ts *TestSuite) setupTestProviders(t *testing.T) {
	// SQLite provider for testing
	sqliteConfig := database.ProviderConfig{
		Name:          "test-sqlite",
		Provider:      database.ProviderLocal,
		DatabaseType:  database.SQLite,
		ConnectionURL: ":memory:",
		MaxOpenConns:  5,
		MaxIdleConns:  2,
	}

	if err := ts.databaseManager.AddProvider("test-sqlite", sqliteConfig); err != nil {
		t.Fatalf("Failed to add SQLite test provider: %v", err)
	}

	// Connect to test provider
	if err := ts.databaseManager.ConnectProvider(ts.testContext, "test-sqlite"); err != nil {
		t.Fatalf("Failed to connect to SQLite test provider: %v", err)
	}

	// Create test tables
	ts.createTestTables(t)
}

// createTestTables creates test tables with sample data
func (ts *TestSuite) createTestTables(t *testing.T) {
	provider := "test-sqlite"

	// Create users table
	createUsersTable := `
		CREATE TABLE test_users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username VARCHAR(50) UNIQUE NOT NULL,
			email VARCHAR(100) UNIQUE NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)
	`

	if _, err := ts.databaseManager.ExecuteQuery(ts.testContext, provider, createUsersTable); err != nil {
		t.Fatalf("Failed to create test_users table: %v", err)
	}

	// Insert test data
	insertUsers := `
		INSERT INTO test_users (username, email) VALUES 
		('alice', 'alice@example.com'),
		('bob', 'bob@example.com'),
		('charlie', 'charlie@example.com')
	`

	if _, err := ts.databaseManager.ExecuteQuery(ts.testContext, provider, insertUsers); err != nil {
		t.Fatalf("Failed to insert test data: %v", err)
	}

	// Create orders table
	createOrdersTable := `
		CREATE TABLE test_orders (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER,
			amount DECIMAL(10,2),
			status VARCHAR(20) DEFAULT 'pending',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (user_id) REFERENCES test_users(id)
		)
	`

	if _, err := ts.databaseManager.ExecuteQuery(ts.testContext, provider, createOrdersTable); err != nil {
		t.Fatalf("Failed to create test_orders table: %v", err)
	}

	// Insert order test data
	insertOrders := `
		INSERT INTO test_orders (user_id, amount, status) VALUES 
		(1, 29.99, 'completed'),
		(2, 49.99, 'pending'),
		(1, 19.99, 'completed'),
		(3, 99.99, 'completed')
	`

	if _, err := ts.databaseManager.ExecuteQuery(ts.testContext, provider, insertOrders); err != nil {
		t.Fatalf("Failed to insert order test data: %v", err)
	}
}

// Database Provider Tests

func TestDatabaseProviders(t *testing.T) {
	suite := NewTestSuite()
	suite.SetUp(t)
	defer suite.TearDown(t)

	t.Run("Provider Management", func(t *testing.T) {
		suite.TestProviderManagement(t)
	})

	t.Run("Query Execution", func(t *testing.T) {
		suite.TestQueryExecution(t)
	})

	t.Run("Schema Operations", func(t *testing.T) {
		suite.TestSchemaOperations(t)
	})

	t.Run("Connection Health", func(t *testing.T) {
		suite.TestConnectionHealth(t)
	})

	t.Run("Error Handling", func(t *testing.T) {
		suite.TestErrorHandling(t)
	})
}

func (ts *TestSuite) TestProviderManagement(t *testing.T) {
	// Test listing providers
	providers := ts.databaseManager.ListProviders()
	if len(providers) == 0 {
		t.Error("Expected at least one provider")
	}

	// Test getting provider info
	info, err := ts.databaseManager.GetConnectionInfo("test-sqlite")
	if err != nil {
		t.Errorf("Failed to get connection info: %v", err)
	}

	if info.Provider != database.ProviderLocal {
		t.Errorf("Expected provider type %v, got %v", database.ProviderLocal, info.Provider)
	}

	// Test provider health check
	healthResults := ts.databaseManager.HealthCheck(ts.testContext)
	if health, exists := healthResults["test-sqlite"]; exists {
		if health.Status != "healthy" {
			t.Errorf("Expected healthy status, got %s", health.Status)
		}
	} else {
		t.Error("Health check result not found for test-sqlite")
	}
}

func (ts *TestSuite) TestQueryExecution(t *testing.T) {
	provider := "test-sqlite"

	// Test simple SELECT query
	result, err := ts.databaseManager.ExecuteQuery(ts.testContext, provider, "SELECT COUNT(*) as count FROM test_users")
	if err != nil {
		t.Errorf("Failed to execute COUNT query: %v", err)
		return
	}

	if len(result.Rows) != 1 {
		t.Errorf("Expected 1 row, got %d", len(result.Rows))
		return
	}

	count, ok := result.Rows[0]["count"].(int64)
	if !ok {
		t.Error("Count result is not int64")
		return
	}

	if count != 3 {
		t.Errorf("Expected 3 users, got %d", count)
	}

	// Test SELECT with WHERE clause
	result, err = ts.databaseManager.ExecuteQuery(ts.testContext, provider, "SELECT username FROM test_users WHERE email LIKE '%alice%'")
	if err != nil {
		t.Errorf("Failed to execute WHERE query: %v", err)
		return
	}

	if len(result.Rows) != 1 {
		t.Errorf("Expected 1 row, got %d", len(result.Rows))
		return
	}

	username := result.Rows[0]["username"].(string)
	if username != "alice" {
		t.Errorf("Expected username 'alice', got '%s'", username)
	}

	// Test JOIN query
	joinQuery := `
		SELECT u.username, COUNT(o.id) as order_count 
		FROM test_users u 
		LEFT JOIN test_orders o ON u.id = o.user_id 
		GROUP BY u.username 
		ORDER BY u.username
	`

	result, err = ts.databaseManager.ExecuteQuery(ts.testContext, provider, joinQuery)
	if err != nil {
		t.Errorf("Failed to execute JOIN query: %v", err)
		return
	}

	if len(result.Rows) != 3 {
		t.Errorf("Expected 3 rows, got %d", len(result.Rows))
	}
}

func (ts *TestSuite) TestSchemaOperations(t *testing.T) {
	provider := "test-sqlite"

	// Test getting table names
	tables, err := ts.databaseManager.GetTableNames(ts.testContext, provider)
	if err != nil {
		t.Errorf("Failed to get table names: %v", err)
		return
	}

	expectedTables := []string{"test_users", "test_orders"}
	for _, expected := range expectedTables {
		found := false
		for _, table := range tables {
			if table == expected {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Expected table '%s' not found", expected)
		}
	}

	// Test getting schema
	schema, err := ts.databaseManager.GetSchema(ts.testContext, provider)
	if err != nil {
		t.Errorf("Failed to get schema: %v", err)
		return
	}

	if len(schema) == 0 {
		t.Error("Expected non-empty schema")
	}

	// Test DDL generation
	ddl, err := ts.databaseManager.GenerateDDL(ts.testContext, provider, "test_users")
	if err != nil {
		t.Errorf("Failed to generate DDL: %v", err)
		return
	}

	if len(ddl) == 0 {
		t.Error("Expected non-empty DDL")
	}
}

func (ts *TestSuite) TestConnectionHealth(t *testing.T) {
	provider := "test-sqlite"

	// Test ping
	pingResults := ts.databaseManager.PingAll(ts.testContext)
	if err, exists := pingResults[provider]; exists && err != nil {
		t.Errorf("Ping failed: %v", err)
	}

	// Test enhanced health check
	healthResults := ts.databaseManager.EnhancedHealthCheck(ts.testContext)
	if health, exists := healthResults[provider]; exists {
		if health.Status != "healthy" {
			t.Errorf("Expected healthy status, got %s with error: %s", health.Status, health.Error)
		}
	}

	// Test validation
	validationResults := ts.databaseManager.ValidateAllProviders(ts.testContext)
	if err, exists := validationResults[provider]; exists && err != nil {
		t.Errorf("Validation failed: %v", err)
	}
}

func (ts *TestSuite) TestErrorHandling(t *testing.T) {
	provider := "test-sqlite"

	// Test invalid query
	_, err := ts.databaseManager.ExecuteQuery(ts.testContext, provider, "SELECT * FROM non_existent_table")
	if err == nil {
		t.Error("Expected error for invalid query")
		return
	}

	// Check if error is properly classified
	if mcpdbErr, ok := err.(*database.MCPDBError); ok {
		if mcpdbErr.Code != database.ErrTableNotFound {
			t.Errorf("Expected error code %s, got %s", database.ErrTableNotFound, mcpdbErr.Code)
		}

		if len(mcpdbErr.Suggestions) == 0 {
			t.Error("Expected error suggestions")
		}
	} else {
		t.Error("Error should be of type MCPDBError")
	}

	// Test invalid provider
	_, err = ts.databaseManager.ExecuteQuery(ts.testContext, "non-existent-provider", "SELECT 1")
	if err == nil {
		t.Error("Expected error for invalid provider")
	}
}

// Authentication Tests

func TestAuthentication(t *testing.T) {
	suite := NewTestSuite()
	suite.SetUp(t)
	defer suite.TearDown(t)

	t.Run("User Registration", func(t *testing.T) {
		suite.TestUserRegistration(t)
	})

	t.Run("User Login", func(t *testing.T) {
		suite.TestUserLogin(t)
	})

	t.Run("Token Management", func(t *testing.T) {
		suite.TestTokenManagement(t)
	})

	t.Run("Permission System", func(t *testing.T) {
		suite.TestPermissionSystem(t)
	})
}

func (ts *TestSuite) TestUserRegistration(t *testing.T) {
	// Test successful registration
	req := auth.RegisterRequest{
		Username:  "new_test_user",
		Email:     "newuser@test.mcpdb.local",
		Password:  "secure_password_123",
		FirstName: "New",
		LastName:  "User",
	}

	user, err := ts.authManager.Register(ts.testContext, req)
	if err != nil {
		t.Errorf("Registration failed: %v", err)
		return
	}

	if user.Username != req.Username {
		t.Errorf("Expected username %s, got %s", req.Username, user.Username)
	}

	if user.Role != auth.RoleUser {
		t.Errorf("Expected default role %s, got %s", auth.RoleUser, user.Role)
	}

	// Test duplicate username
	_, err = ts.authManager.Register(ts.testContext, req)
	if err == nil {
		t.Error("Expected error for duplicate username")
	}

	// Test invalid email
	invalidReq := req
	invalidReq.Username = "another_user"
	invalidReq.Email = "invalid-email"

	_, err = ts.authManager.Register(ts.testContext, invalidReq)
	if err == nil {
		t.Error("Expected error for invalid email")
	}
}

func (ts *TestSuite) TestUserLogin(t *testing.T) {
	if len(ts.testUsers) == 0 {
		t.Fatal("No test users available")
	}

	// Test successful login
	loginReq := auth.LoginRequest{
		Username: "test_user",
		Password: "user_password_123",
	}

	response, err := ts.authManager.Login(ts.testContext, loginReq)
	if err != nil {
		t.Errorf("Login failed: %v", err)
		return
	}

	if response.Token == "" {
		t.Error("Expected non-empty token")
	}

	if response.RefreshToken == "" {
		t.Error("Expected non-empty refresh token")
	}

	if response.User.Username != "test_user" {
		t.Errorf("Expected user 'test_user', got '%s'", response.User.Username)
	}

	// Test invalid credentials
	invalidReq := loginReq
	invalidReq.Password = "wrong_password"

	_, err = ts.authManager.Login(ts.testContext, invalidReq)
	if err == nil {
		t.Error("Expected error for invalid credentials")
	}

	// Test non-existent user
	nonExistentReq := loginReq
	nonExistentReq.Username = "non_existent_user"

	_, err = ts.authManager.Login(ts.testContext, nonExistentReq)
	if err == nil {
		t.Error("Expected error for non-existent user")
	}
}

func (ts *TestSuite) TestTokenManagement(t *testing.T) {
	// Login to get tokens
	loginReq := auth.LoginRequest{
		Username: "test_user",
		Password: "user_password_123",
	}

	loginResp, err := ts.authManager.Login(ts.testContext, loginReq)
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}

	// Test token validation
	user, err := ts.authManager.ValidateToken(ts.testContext, loginResp.Token)
	if err != nil {
		t.Errorf("Token validation failed: %v", err)
		return
	}

	if user.Username != "test_user" {
		t.Errorf("Expected user 'test_user', got '%s'", user.Username)
	}

	// Test token refresh
	refreshResp, err := ts.authManager.RefreshToken(ts.testContext, loginResp.RefreshToken)
	if err != nil {
		t.Errorf("Token refresh failed: %v", err)
		return
	}

	if refreshResp.Token == "" {
		t.Error("Expected new token from refresh")
	}

	if refreshResp.Token == loginResp.Token {
		t.Error("Expected different token after refresh")
	}

	// Test logout
	err = ts.authManager.Logout(ts.testContext, refreshResp.Token)
	if err != nil {
		t.Errorf("Logout failed: %v", err)
	}
}

func (ts *TestSuite) TestPermissionSystem(t *testing.T) {
	if len(ts.testUsers) < 2 {
		t.Fatal("Need at least 2 test users")
	}

	adminUser := ts.testUsers[0]   // admin
	regularUser := ts.testUsers[1] // user

	// Test admin permissions
	hasPermission := ts.authManager.HasPermission(adminUser, "providers", "create")
	if !hasPermission {
		t.Error("Admin should have all permissions")
	}

	// Test regular user permissions
	hasPermission = ts.authManager.HasPermission(regularUser, "providers", "create")
	if hasPermission {
		t.Error("Regular user should not have provider creation permission")
	}

	hasPermission = ts.authManager.HasPermission(regularUser, "queries", "read")
	if !hasPermission {
		t.Error("Regular user should have query read permission")
	}
}

// Billing Tests

func TestBilling(t *testing.T) {
	suite := NewTestSuite()
	suite.SetUp(t)
	defer suite.TearDown(t)

	t.Run("Subscription Management", func(t *testing.T) {
		suite.TestSubscriptionManagement(t)
	})

	t.Run("Plan Management", func(t *testing.T) {
		suite.TestPlanManagement(t)
	})

	t.Run("Feature Access", func(t *testing.T) {
		suite.TestFeatureAccess(t)
	})

	t.Run("Usage Limits", func(t *testing.T) {
		suite.TestUsageLimits(t)
	})
}

func (ts *TestSuite) TestSubscriptionManagement(t *testing.T) {
	if len(ts.testUsers) == 0 {
		t.Fatal("No test users available")
	}

	userID := ts.testUsers[0].ID

	// Test creating free subscription
	subscription, err := ts.billingManager.CreateSubscription(ts.testContext, userID, "free")
	if err != nil {
		t.Errorf("Failed to create free subscription: %v", err)
		return
	}

	if subscription.PlanID != "free" {
		t.Errorf("Expected plan 'free', got '%s'", subscription.PlanID)
	}

	if subscription.Status != billing.StatusActive {
		t.Errorf("Expected status 'active', got '%s'", subscription.Status)
	}

	// Test upgrading subscription
	upgraded, err := ts.billingManager.UpdateSubscription(ts.testContext, subscription.ID, "pro")
	if err != nil {
		t.Errorf("Failed to upgrade subscription: %v", err)
		return
	}

	if upgraded.PlanID != "pro" {
		t.Errorf("Expected upgraded plan 'pro', got '%s'", upgraded.PlanID)
	}

	// Test canceling subscription
	canceled, err := ts.billingManager.CancelSubscription(ts.testContext, subscription.ID, false)
	if err != nil {
		t.Errorf("Failed to cancel subscription: %v", err)
		return
	}

	if !canceled.CancelAtPeriodEnd {
		t.Error("Expected CancelAtPeriodEnd to be true")
	}
}

func (ts *TestSuite) TestPlanManagement(t *testing.T) {
	// Test getting available plans
	plans := ts.billingManager.GetAvailablePlans()
	if len(plans) == 0 {
		t.Error("Expected at least one available plan")
		return
	}

	// Test getting specific plan
	plan, err := ts.billingManager.GetPlan("pro")
	if err != nil {
		t.Errorf("Failed to get pro plan: %v", err)
		return
	}

	if plan.Name != "Professional" {
		t.Errorf("Expected plan name 'Professional', got '%s'", plan.Name)
	}

	if plan.Price != 2900 {
		t.Errorf("Expected price 2900, got %d", plan.Price)
	}

	// Test invalid plan
	_, err = ts.billingManager.GetPlan("invalid-plan")
	if err == nil {
		t.Error("Expected error for invalid plan")
	}
}

func (ts *TestSuite) TestFeatureAccess(t *testing.T) {
	if len(ts.testUsers) == 0 {
		t.Fatal("No test users available")
	}

	userID := ts.testUsers[0].ID

	// Create free subscription
	_, err := ts.billingManager.CreateSubscription(ts.testContext, userID, "free")
	if err != nil {
		t.Fatalf("Failed to create subscription: %v", err)
	}

	// Test free plan features
	hasAccess, err := ts.billingManager.CheckFeatureAccess(ts.testContext, userID, "basic_queries")
	if err != nil {
		t.Errorf("Feature access check failed: %v", err)
		return
	}

	if !hasAccess {
		t.Error("Free plan should have access to basic_queries")
	}

	// Test premium feature
	hasAccess, err = ts.billingManager.CheckFeatureAccess(ts.testContext, userID, "performance_monitoring")
	if err != nil {
		t.Errorf("Feature access check failed: %v", err)
		return
	}

	if hasAccess {
		t.Error("Free plan should not have access to performance_monitoring")
	}

	// Upgrade to pro and test again
	subscription, _ := ts.billingManager.GetUserSubscription(ts.testContext, userID)
	_, err = ts.billingManager.UpdateSubscription(ts.testContext, subscription.ID, "pro")
	if err != nil {
		t.Errorf("Failed to upgrade subscription: %v", err)
		return
	}

	hasAccess, err = ts.billingManager.CheckFeatureAccess(ts.testContext, userID, "performance_monitoring")
	if err != nil {
		t.Errorf("Feature access check failed: %v", err)
		return
	}

	if !hasAccess {
		t.Error("Pro plan should have access to performance_monitoring")
	}
}

func (ts *TestSuite) TestUsageLimits(t *testing.T) {
	if len(ts.testUsers) == 0 {
		t.Fatal("No test users available")
	}

	userID := ts.testUsers[0].ID

	// Create free subscription
	_, err := ts.billingManager.CreateSubscription(ts.testContext, userID, "free")
	if err != nil {
		t.Fatalf("Failed to create subscription: %v", err)
	}

	// Test provider limit for free plan (max 2)
	exceeded, err := ts.billingManager.CheckUsageLimit(ts.testContext, userID, "providers", 1)
	if err != nil {
		t.Errorf("Usage limit check failed: %v", err)
		return
	}

	if exceeded {
		t.Error("Should not exceed provider limit with 1 provider")
	}

	exceeded, err = ts.billingManager.CheckUsageLimit(ts.testContext, userID, "providers", 3)
	if err != nil {
		t.Errorf("Usage limit check failed: %v", err)
		return
	}

	if !exceeded {
		t.Error("Should exceed provider limit with 3 providers on free plan")
	}

	// Test query limit for free plan (max 100)
	exceeded, err = ts.billingManager.CheckUsageLimit(ts.testContext, userID, "queries", 50)
	if err != nil {
		t.Errorf("Usage limit check failed: %v", err)
		return
	}

	if exceeded {
		t.Error("Should not exceed query limit with 50 queries")
	}

	exceeded, err = ts.billingManager.CheckUsageLimit(ts.testContext, userID, "queries", 150)
	if err != nil {
		t.Errorf("Usage limit check failed: %v", err)
		return
	}

	if !exceeded {
		t.Error("Should exceed query limit with 150 queries on free plan")
	}
}

// Integration Tests

func TestIntegration(t *testing.T) {
	suite := NewTestSuite()
	suite.SetUp(t)
	defer suite.TearDown(t)

	t.Run("End-to-End User Journey", func(t *testing.T) {
		suite.TestEndToEndUserJourney(t)
	})

	t.Run("Multi-Provider Operations", func(t *testing.T) {
		suite.TestMultiProviderOperations(t)
	})

	t.Run("System Resilience", func(t *testing.T) {
		suite.TestSystemResilience(t)
	})
}

func (ts *TestSuite) TestEndToEndUserJourney(t *testing.T) {
	// 1. User registration
	registerReq := auth.RegisterRequest{
		Username:  "journey_user",
		Email:     "journey@test.mcpdb.local",
		Password:  "secure_password_123",
		FirstName: "Journey",
		LastName:  "User",
	}

	user, err := ts.authManager.Register(ts.testContext, registerReq)
	if err != nil {
		t.Fatalf("User registration failed: %v", err)
	}

	// 2. User login
	loginReq := auth.LoginRequest{
		Username: registerReq.Username,
		Password: registerReq.Password,
	}

	loginResp, err := ts.authManager.Login(ts.testContext, loginReq)
	if err != nil {
		t.Fatalf("User login failed: %v", err)
	}

	// 3. Create free subscription
	subscription, err := ts.billingManager.CreateSubscription(ts.testContext, user.ID, "free")
	if err != nil {
		t.Fatalf("Subscription creation failed: %v", err)
	}

	// 4. Execute queries
	result, err := ts.databaseManager.ExecuteQuery(ts.testContext, "test-sqlite", "SELECT COUNT(*) as count FROM test_users")
	if err != nil {
		t.Fatalf("Query execution failed: %v", err)
	}

	if len(result.Rows) != 1 {
		t.Errorf("Expected 1 row, got %d", len(result.Rows))
	}

	// 5. Check feature access
	hasAccess, err := ts.billingManager.CheckFeatureAccess(ts.testContext, user.ID, "basic_queries")
	if err != nil || !hasAccess {
		t.Errorf("Should have access to basic queries: %v", err)
	}

	// 6. Upgrade subscription
	_, err = ts.billingManager.UpdateSubscription(ts.testContext, subscription.ID, "pro")
	if err != nil {
		t.Errorf("Subscription upgrade failed: %v", err)
	}

	// 7. Verify new feature access
	hasAccess, err = ts.billingManager.CheckFeatureAccess(ts.testContext, user.ID, "performance_monitoring")
	if err != nil || !hasAccess {
		t.Errorf("Should have access to performance monitoring after upgrade: %v", err)
	}

	// 8. Logout
	err = ts.authManager.Logout(ts.testContext, loginResp.Token)
	if err != nil {
		t.Errorf("Logout failed: %v", err)
	}

	t.Logf("End-to-end user journey completed successfully for user %s", user.Username)
}

func (ts *TestSuite) TestMultiProviderOperations(t *testing.T) {
	// This would test operations across multiple database providers
	// For now, we only have SQLite test provider

	providers := ts.databaseManager.ListProviders()
	if len(providers) == 0 {
		t.Fatal("No providers available for testing")
	}

	// Test concurrent operations
	results := make(chan error, len(providers))

	for _, provider := range providers {
		go func(p string) {
			_, err := ts.databaseManager.ExecuteQuery(ts.testContext, p, "SELECT 1 as test")
			results <- err
		}(provider)
	}

	// Collect results
	for i := 0; i < len(providers); i++ {
		if err := <-results; err != nil {
			t.Errorf("Concurrent query failed: %v", err)
		}
	}
}

func (ts *TestSuite) TestSystemResilience(t *testing.T) {
	// Test system behavior under various failure conditions

	// 1. Test with invalid queries
	invalidQueries := []string{
		"SELECT * FROM non_existent_table",
		"INVALID SQL SYNTAX",
		"DROP TABLE test_users", // Should be prevented by permissions
	}

	for _, query := range invalidQueries {
		_, err := ts.databaseManager.ExecuteQuery(ts.testContext, "test-sqlite", query)
		if err == nil {
			t.Errorf("Expected error for invalid query: %s", query)
		}

		// Verify error is properly classified
		if mcpdbErr, ok := err.(*database.MCPDBError); ok {
			if len(mcpdbErr.Suggestions) == 0 {
				t.Errorf("Expected suggestions for error: %s", mcpdbErr.Message)
			}
		}
	}

	// 2. Test connection recovery
	// Simulate connection loss and recovery
	err := ts.databaseManager.DisconnectAll()
	if err != nil {
		t.Logf("Warning: Failed to disconnect all: %v", err)
	}

	// Reconnect
	err = ts.databaseManager.ConnectAll(ts.testContext)
	if err != nil {
		t.Errorf("Failed to reconnect after disconnect: %v", err)
	}

	// Verify system is still functional
	_, err = ts.databaseManager.ExecuteQuery(ts.testContext, "test-sqlite", "SELECT 1")
	if err != nil {
		t.Errorf("System not functional after reconnection: %v", err)
	}

	// 3. Test timeout handling
	ctx, cancel := context.WithTimeout(ts.testContext, 1*time.Millisecond)
	defer cancel()

	// This should timeout
	_, err = ts.databaseManager.ExecuteQuery(ctx, "test-sqlite", "SELECT * FROM test_users")
	if err == nil {
		t.Error("Expected timeout error")
	}
}

// Benchmark Tests

func BenchmarkQueryExecution(b *testing.B) {
	suite := NewTestSuite()
	suite.SetUp(&testing.T{}) // Convert to T for setup
	defer suite.TearDown(&testing.T{})

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, err := suite.databaseManager.ExecuteQuery(suite.testContext, "test-sqlite", "SELECT COUNT(*) FROM test_users")
		if err != nil {
			b.Errorf("Query failed: %v", err)
		}
	}
}

func BenchmarkAuthToken(b *testing.B) {
	suite := NewTestSuite()
	suite.SetUp(&testing.T{})
	defer suite.TearDown(&testing.T{})

	user := suite.testUsers[0]
	tokenManager := auth.NewTokenManager(auth.DefaultAuthConfig())

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		token, _, err := tokenManager.GenerateToken(user)
		if err != nil {
			b.Errorf("Token generation failed: %v", err)
		}

		_, err = tokenManager.ValidateToken(token)
		if err != nil {
			b.Errorf("Token validation failed: %v", err)
		}
	}
}

func BenchmarkFeatureAccess(b *testing.B) {
	suite := NewTestSuite()
	suite.SetUp(&testing.T{})
	defer suite.TearDown(&testing.T{})

	userID := suite.testUsers[0].ID

	// Create subscription
	suite.billingManager.CreateSubscription(suite.testContext, userID, "pro")

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, err := suite.billingManager.CheckFeatureAccess(suite.testContext, userID, "performance_monitoring")
		if err != nil {
			b.Errorf("Feature access check failed: %v", err)
		}
	}
}
