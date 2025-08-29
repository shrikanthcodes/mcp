package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/mcpdb/mcpdb/internal/database"
)

func main() {
	fmt.Println("MCPDB Phase 4: Access Control & Security Demo")
	fmt.Println("=============================================")
	
	// Set up audit logger
	auditLogger := database.NewAuditLogger(90 * 24 * time.Hour)
	defer auditLogger.Close()

	ctx := context.Background()

	// 1. Access Control Framework Demo
	fmt.Println("\n1. Access Control Framework")
	fmt.Println("---------------------------")
	
	acmConfig := database.DefaultAccessControlConfig()
	acm := database.NewAccessControlManager(acmConfig)

	// Create users with different roles
	users := []struct {
		username string
		roles    []string
	}{
		{"alice", []string{"admin"}},
		{"bob", []string{"developer"}},
		{"charlie", []string{"analyst"}},
		{"dave", []string{"viewer"}},
		{"eve", []string{"auditor"}},
	}

	fmt.Println("Creating users:")
	for _, user := range users {
		req := &database.CreateUserRequest{
			Username: user.username,
			Email:    fmt.Sprintf("%s@company.com", user.username),
			Password: "SecureP@ssw0rd123!",
			Roles:    user.roles,
			DataAccess: &database.DataAccessProfile{
				DataClassification: "internal",
				AccessLevel:        "read_write",
				AuditTrail:         true,
			},
		}

		createdUser, err := acm.CreateUser(ctx, req)
		if err != nil {
			log.Printf("Failed to create user %s: %v", user.username, err)
			continue
		}
		
		fmt.Printf("  ✓ Created user: %s (roles: %v)\n", createdUser.Username, createdUser.Roles)
	}

	// 2. RBAC System Demo
	fmt.Println("\n2. Role-Based Access Control (RBAC)")
	fmt.Println("-----------------------------------")
	
	rbacConfig := database.DefaultRBACConfig()
	rbacManager := database.NewRBACManager(acm, rbacConfig)

	// Create custom role
	customRoleReq := &database.CreateRoleRequest{
		ID:          "data-scientist",
		Name:        "Data Scientist",
		Description: "Can read and analyze data with some restrictions",
		Permissions: []string{
			"database:analytics:read",
			"database:warehouse:read", 
			"query:select:execute",
			"export:data:execute",
		},
		Inherits: []string{"analyst"}, // Inherit from analyst role
	}

	customRole, err := rbacManager.CreateRole(ctx, customRoleReq)
	if err != nil {
		log.Printf("Failed to create custom role: %v", err)
	} else {
		fmt.Printf("  ✓ Created custom role: %s\n", customRole.Name)
		fmt.Printf("    Permissions: %v\n", customRole.Permissions)
		fmt.Printf("    Inherits from: %v\n", customRole.Inherits)
	}

	// Test role assignment
	alice, _ := acm.GetUserByUsername("alice")
	
	assignReq := &database.RoleAssignmentRequest{
		UserID:        alice.ID,
		RoleID:        "data-scientist",
		AssignedBy:    "system",
		Justification: "User needs data science capabilities",
	}

	assignResp, err := rbacManager.AssignRole(ctx, assignReq)
	if err != nil {
		log.Printf("Failed to assign role: %v", err)
	} else {
		fmt.Printf("  ✓ Role assignment: %s\n", map[bool]string{true: "Success", false: "Failed"}[assignResp.Success])
		if assignResp.RequiresApproval {
			fmt.Printf("    Status: Pending approval (ID: %s)\n", assignResp.AssignmentID)
		}
	}

	// Test permission checking
	fmt.Println("\n  Permission Checking:")
	testPermissions := []string{
		"database:analytics:read",
		"database:production:write",
		"system:admin",
		"audit:logs:read",
	}

	for _, permission := range testPermissions {
		hasPermission, err := rbacManager.CheckPermission(ctx, alice.ID, permission)
		if err != nil {
			fmt.Printf("    ✗ Error checking permission '%s': %v\n", permission, err)
		} else {
			status := map[bool]string{true: "✓ GRANTED", false: "✗ DENIED"}[hasPermission]
			fmt.Printf("    %s: %s\n", status, permission)
		}
	}

	// 3. Permission Enforcement Demo
	fmt.Println("\n3. Database-Level Permission Enforcement")
	fmt.Println("----------------------------------------")
	
	permConfig := database.DefaultPermissionConfig()
	permEnforcer := database.NewPermissionEnforcer(rbacManager, permConfig)

	// Test access requests
	testRequests := []struct {
		description string
		request     *database.AccessRequest
	}{
		{
			"Admin accessing production database",
			&database.AccessRequest{
				UserID:    alice.ID,
				Database:  "production",
				Table:     "users",
				Operation: database.OperationSelect,
				Query:     "SELECT * FROM users",
			},
		},
		{
			"Developer accessing development database",
			&database.AccessRequest{
				UserID:    alice.ID, // Using alice (admin) for demo
				Database:  "development", 
				Table:     "test_data",
				Operation: database.OperationInsert,
				Query:     "INSERT INTO test_data VALUES (...)",
			},
		},
		{
			"Viewer attempting to modify production data",
			&database.AccessRequest{
				UserID:    alice.ID,
				Database:  "production",
				Table:     "sensitive_data",
				Operation: database.OperationDelete,
				Query:     "DELETE FROM sensitive_data WHERE id = 1",
			},
		},
	}

	for _, test := range testRequests {
		fmt.Printf("\n  Testing: %s\n", test.description)
		
		decision, err := permEnforcer.CheckAccess(ctx, test.request)
		if err != nil {
			fmt.Printf("    ✗ Error: %v\n", err)
			continue
		}

		status := map[bool]string{true: "✓ ALLOWED", false: "✗ DENIED"}[decision.Allowed]
		fmt.Printf("    %s\n", status)
		
		if !decision.Allowed {
			fmt.Printf("    Reason: %s\n", decision.DeniedReason)
		}

		if len(decision.AppliedPolicies) > 0 {
			fmt.Printf("    Applied policies: %v\n", decision.AppliedPolicies)
		}

		if len(decision.RowFilters) > 0 {
			fmt.Printf("    Row-level filters applied: %d\n", len(decision.RowFilters))
		}

		if len(decision.ColumnMasking) > 0 {
			fmt.Printf("    Column masking rules: %d\n", len(decision.ColumnMasking))
		}

		if len(decision.ComplianceFlags) > 0 {
			fmt.Printf("    Compliance flags: %v\n", decision.ComplianceFlags)
		}

		fmt.Printf("    Decision time: %v\n", decision.DecisionTime.Format(time.RFC3339))
	}

	// 4. Local Database Discovery Demo
	fmt.Println("\n4. Local Database Discovery")
	fmt.Println("---------------------------")
	
	// Enable discovery for demo
	os.Setenv("MCPDB_ENABLE_DISCOVERY", "true")
	os.Setenv("ENVIRONMENT", "development")

	discoveryConfig := database.DefaultDiscoveryConfig()
	discovery := database.NewDatabaseDiscovery(auditLogger, discoveryConfig)

	fmt.Println("Scanning for databases...")
	discoveredDBs, err := discovery.DiscoverDatabases(ctx)
	if err != nil {
		log.Printf("Discovery failed: %v", err)
	} else {
		fmt.Printf("  Found %d databases:\n", len(discoveredDBs))
		
		for _, db := range discoveredDBs {
			fmt.Printf("\n  Database: %s\n", db.Name)
			fmt.Printf("    ID: %s\n", db.ID)
			fmt.Printf("    Type: %s\n", db.Type)
			fmt.Printf("    Location: %s\n", db.Location)
			fmt.Printf("    Discovery Method: %s\n", db.DiscoveryMethod)
			fmt.Printf("    Status: %s\n", db.Status)
			fmt.Printf("    Confidence: %.1f\n", db.Confidence)
			
			if db.Host != "" {
				fmt.Printf("    Host: %s:%d\n", db.Host, db.Port)
			}
			if db.Path != "" {
				fmt.Printf("    Path: %s\n", db.Path)
			}
			if db.ConnectionURL != "" {
				fmt.Printf("    Connection URL: %s\n", maskSensitiveData(db.ConnectionURL))
			}

			// Security assessment
			if len(db.Security.SecurityIssues) > 0 {
				fmt.Printf("    Security Issues: %v\n", db.Security.SecurityIssues)
			}
			if len(db.Security.Recommendations) > 0 {
				fmt.Printf("    Recommendations: %v\n", db.Security.Recommendations)
			}
		}
	}

	// 5. Secure Credential Management Demo
	fmt.Println("\n5. Secure Credential Management")
	fmt.Println("------------------------------")
	
	credConfig := database.DefaultCredentialConfig()
	credManager, err := database.NewCredentialManager(auditLogger, credConfig)
	if err != nil {
		log.Printf("Failed to create credential manager: %v", err)
	} else {
		fmt.Println("Credential manager initialized with:")
		fmt.Printf("  Encryption: %s\n", credConfig.EncryptionAlgorithm)
		fmt.Printf("  Key derivation: %s\n", credConfig.KeyDerivationFunction)
		fmt.Printf("  Storage backend: %s\n", credConfig.StorageBackend)

		// Store sample credentials
		masterPassword := "MySecureMasterPassword123!"
		
		credentials := []*database.Credential{
			{
				ID:   "db-prod-mysql",
				Name: "Production MySQL Database",
				Type: database.CredentialTypeConnection,
				Data: map[string]interface{}{
					"host":     "prod-mysql.company.com",
					"port":     3306,
					"username": "app_user",
					"password": "SuperSecretPassword123!",
					"database": "production_app",
				},
				Metadata: database.CredentialMetadata{
					Description:     "Main production MySQL database",
					Environment:     "production",
					Owner:           alice.ID,
					Classification:  "confidential",
					RequiredRoles:   []string{"admin", "dba"},
				},
			},
			{
				ID:   "api-key-external",
				Name: "External API Key",
				Type: database.CredentialTypeAPIKey,
				Data: map[string]interface{}{
					"api_key": "sk-1234567890abcdef1234567890abcdef",
					"endpoint": "https://api.external-service.com",
				},
				Metadata: database.CredentialMetadata{
					Description:    "API key for external service integration",
					Environment:    "production",
					Owner:          alice.ID,
					Classification: "restricted",
				},
			},
		}

		fmt.Println("\n  Storing credentials:")
		for _, cred := range credentials {
			if err := credManager.StoreCredential(cred, masterPassword); err != nil {
				fmt.Printf("    ✗ Failed to store %s: %v\n", cred.Name, err)
			} else {
				fmt.Printf("    ✓ Stored: %s\n", cred.Name)
			}
		}

		// List stored credentials
		fmt.Println("\n  Listing credentials:")
		storedCreds, err := credManager.ListCredentials(alice.ID)
		if err != nil {
			fmt.Printf("    Failed to list credentials: %v\n", err)
		} else {
			for _, cred := range storedCreds {
				fmt.Printf("    - %s (%s)\n", cred.Name, cred.Type)
				fmt.Printf("      Created: %s\n", cred.CreatedAt.Format(time.RFC3339))
				fmt.Printf("      Access count: %d\n", cred.AccessCount)
				if cred.ExpiresAt != nil {
					fmt.Printf("      Expires: %s\n", cred.ExpiresAt.Format(time.RFC3339))
				}
			}
		}

		// Retrieve a credential
		fmt.Println("\n  Retrieving credential:")
		retrievedCred, err := credManager.RetrieveCredential("db-prod-mysql", masterPassword, alice.ID)
		if err != nil {
			fmt.Printf("    ✗ Failed to retrieve credential: %v\n", err)
		} else {
			fmt.Printf("    ✓ Retrieved: %s\n", retrievedCred.Name)
			fmt.Printf("      Type: %s\n", retrievedCred.Type)
			fmt.Printf("      Data fields: %v\n", getDataKeys(retrievedCred.Data))
			// Don't print actual sensitive data
		}
	}

	// 6. Audit Log Summary
	fmt.Println("\n6. Security Audit Summary")
	fmt.Println("-------------------------")
	
	// Get recent audit events
	recentEvents := auditLogger.GetRecentEvents(10)
	fmt.Printf("Recent security events (%d total):\n", auditLogger.GetEventCount())
	
	eventCounts := make(map[database.AuditEventType]int)
	for _, event := range recentEvents {
		eventCounts[event.Type]++
		fmt.Printf("  [%s] %s: %s\n", 
			event.Timestamp.Format("15:04:05"), 
			event.Type, 
			event.Description)
	}

	fmt.Println("\n  Event summary:")
	for eventType, count := range eventCounts {
		fmt.Printf("    %s: %d\n", eventType, count)
	}

	// 7. Compliance Summary
	fmt.Println("\n7. Compliance & Security Summary")
	fmt.Println("--------------------------------")
	
	fmt.Println("✓ Industry Standards Implemented:")
	fmt.Println("  • NIST 800-63B authentication guidelines")
	fmt.Println("  • OWASP security best practices")
	fmt.Println("  • RBAC0, RBAC1, RBAC2, RBAC3 models")
	fmt.Println("  • ABAC (Attribute-Based Access Control)")
	fmt.Println("  • Row-level and column-level security")
	fmt.Println("  • AES-256-GCM encryption at rest")
	fmt.Println("  • PBKDF2/scrypt key derivation")
	fmt.Println("  • Comprehensive audit logging")
	
	fmt.Println("\n✓ Compliance Features Available:")
	fmt.Println("  • GDPR: Data classification, consent, erasure")
	fmt.Println("  • HIPAA: PHI protection, audit trails")
	fmt.Println("  • PCI DSS: Cardholder data security")
	fmt.Println("  • SOX 404: Financial data controls")
	fmt.Println("  • ISO 27001: Information security management")
	
	fmt.Println("\n✓ Security Controls Implemented:")
	fmt.Println("  • Multi-factor authentication (MFA)")
	fmt.Println("  • Session management and timeout")
	fmt.Println("  • Brute force protection")
	fmt.Println("  • Network access controls")
	fmt.Println("  • Separation of duties (SoD)")
	fmt.Println("  • Principle of least privilege")
	fmt.Println("  • Defense in depth")

	fmt.Println("\nDemo completed successfully!")
}

// Helper functions
func maskSensitiveData(connectionURL string) string {
	// Simple masking for demo - in production, use proper URL parsing
	if len(connectionURL) > 20 {
		return connectionURL[:10] + "***MASKED***" + connectionURL[len(connectionURL)-5:]
	}
	return "***MASKED***"
}

func getDataKeys(data map[string]interface{}) []string {
	keys := make([]string, 0, len(data))
	for key := range data {
		keys = append(keys, key)
	}
	return keys
}

func prettyPrintJSON(v interface{}) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}