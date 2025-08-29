package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "github.com/denisenkom/go-mssqldb"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	_ "github.com/mattn/go-sqlite3"
	"github.com/mcpdb/mcpdb/config"
	"github.com/mcpdb/mcpdb/database"
	"github.com/spf13/cobra"
)

type goldenQuery struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	SQL  string `json:"sql"`
}

type goldenRunMetrics struct {
	ConnectUs int64 `json:"connect_us"`
	QueryUs   int64 `json:"query_us"`
	Rows      int   `json:"rows"`
}

type goldenFixture struct {
	QueryID  string             `json:"query_id"`
	Name     string             `json:"name"`
	SQL      string             `json:"sql"`
	Columns  []string           `json:"columns"`
	Rows     [][]interface{}    `json:"rows"`
	RowCount int                `json:"row_count"`
	Runs     []goldenRunMetrics `json:"runs"`
	Error    string             `json:"error,omitempty"`
}

type goldenSummary struct {
	Database      string  `json:"database"`
	Runs          int     `json:"runs"`
	CapturedAt    string  `json:"captured_at"`
	ConnectP50Us  float64 `json:"connect_p50_us"`
	ConnectP95Us  float64 `json:"connect_p95_us"`
	QueryP50Us    float64 `json:"query_p50_us"`
	QueryP95Us    float64 `json:"query_p95_us"`
	TotalQueries  int     `json:"total_queries"`
	FailedQueries int     `json:"failed_queries"`
}

func createGoldenCommand(configPath, databaseName *string) *cobra.Command {
	var (
		outDir      string
		runs        int
		queriesFile string
	)

	cmd := &cobra.Command{
		Use:   "golden",
		Short: "Capture golden query outputs and latency metrics",
		Long:  "Execute a curated set of SQL queries against the specified database, capture JSON fixtures, and compute p50/p95 connect and query latencies.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if *databaseName == "" {
				return fmt.Errorf("database name is required (use -d or --database flag)")
			}

			cfg, err := config.LoadConfig(*configPath)
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			if err := os.MkdirAll(outDir, 0755); err != nil {
				return fmt.Errorf("failed to create output directory: %w", err)
			}

			var queries []goldenQuery
			if strings.TrimSpace(queriesFile) != "" {
				loaded, err := loadQueriesFromFile(queriesFile)
				if err != nil {
					return err
				}
				queries = loaded
			}

			// Get database configuration
			dbConfig, hasConfig := cfg.Databases.Databases[*databaseName]
			if !hasConfig {
				// Fall back to default SQLite behavior
				dbPath := filepath.Join(cfg.Databases.DefaultPath, *databaseName)
				if !strings.HasSuffix(*databaseName, ".db") {
					dbPath += ".db"
				}
				dbConfig = database.DatabaseConfig{
					Type: "sqlite",
					Path: dbPath,
				}
			}

			// Set database-specific queries if not loaded from file
			if len(queries) == 0 {
				queries = getChinookQueriesForDB(string(dbConfig.Type))
			}

			var (
				allConnect []int64
				allQuery   []int64
				failed     int
			)

			for _, q := range queries {
				fixturePath := filepath.Join(outDir, fmt.Sprintf("%s.json", sanitizeFilename(q.ID)))
				fx, err := captureGoldenForQueryWithConfig(dbConfig, q, runs)
				if err != nil {
					// Persist fixture with error for visibility
					fx = &goldenFixture{
						QueryID: q.ID,
						Name:    q.Name,
						SQL:     q.SQL,
						Error:   err.Error(),
					}
					failed++
				}
				// accumulate latencies
				for _, r := range fx.Runs {
					allConnect = append(allConnect, r.ConnectUs)
					allQuery = append(allQuery, r.QueryUs)
				}

				// write fixture file
				if writeErr := writeJSON(fixturePath, fx); writeErr != nil {
					return fmt.Errorf("failed to write fixture %s: %w", fixturePath, writeErr)
				}
				fmt.Printf("Wrote golden fixture: %s\n", fixturePath)
			}

			// compute summary
			sum := &goldenSummary{
				Database:      *databaseName,
				Runs:          runs,
				CapturedAt:    time.Now().Format(time.RFC3339),
				ConnectP50Us:  percentile(allConnect, 50),
				ConnectP95Us:  percentile(allConnect, 95),
				QueryP50Us:    percentile(allQuery, 50),
				QueryP95Us:    percentile(allQuery, 95),
				TotalQueries:  len(queries),
				FailedQueries: failed,
			}
			summaryPath := filepath.Join(outDir, "summary.json")
			if err := writeJSON(summaryPath, sum); err != nil {
				return fmt.Errorf("failed to write summary: %w", err)
			}
			fmt.Printf("Wrote golden summary: %s\n", summaryPath)
			return nil
		},
	}

	cmd.Flags().StringVar(&outDir, "out", filepath.Join("mcpdb", "docs", "examples", "golden"), "Output directory for golden fixtures")
	cmd.Flags().IntVar(&runs, "runs", 3, "Number of runs per query")
	cmd.Flags().StringVar(&queriesFile, "queries-file", "", "Path to JSON file with queries [{id,name,sql}]")

	return cmd
}

func loadQueriesFromFile(path string) ([]goldenQuery, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read queries file: %w", err)
	}
	var queries []goldenQuery
	if err := json.Unmarshal(data, &queries); err != nil {
		return nil, fmt.Errorf("failed to parse queries file: %w", err)
	}
	return queries, nil
}

func getChinookQueriesForDB(dbType string) []goldenQuery {
	switch dbType {
	case "sqlite":
		return []goldenQuery{
			{ID: "album_count", Name: "Album Count", SQL: "SELECT COUNT(*) AS album_count FROM albums"},
			{ID: "top_long_tracks", Name: "Top 5 Longest Tracks", SQL: "SELECT Name, Milliseconds FROM tracks ORDER BY Milliseconds DESC LIMIT 5"},
			{ID: "tracks_by_artist", Name: "Top Artists by Tracks", SQL: "SELECT ar.Name AS artist, COUNT(t.TrackId) AS tracks FROM tracks t JOIN albums al ON t.AlbumId = al.AlbumId JOIN artists ar ON al.ArtistId = ar.ArtistId GROUP BY ar.Name ORDER BY tracks DESC LIMIT 5"},
			{ID: "customers_by_country", Name: "Customers by Country", SQL: "SELECT Country, COUNT(*) AS customers FROM customers GROUP BY Country ORDER BY customers DESC LIMIT 5"},
		}
	case "mysql":
		return []goldenQuery{
			{ID: "album_count", Name: "Album Count", SQL: "SELECT COUNT(*) AS album_count FROM Album"},
			{ID: "top_long_tracks", Name: "Top 5 Longest Tracks", SQL: "SELECT Name, Milliseconds FROM Track ORDER BY Milliseconds DESC LIMIT 5"},
			{ID: "tracks_by_artist", Name: "Top Artists by Tracks", SQL: "SELECT ar.Name AS artist, COUNT(t.TrackId) AS tracks FROM Track t JOIN Album al ON t.AlbumId = al.AlbumId JOIN Artist ar ON al.ArtistId = ar.ArtistId GROUP BY ar.Name ORDER BY tracks DESC LIMIT 5"},
			{ID: "customers_by_country", Name: "Customers by Country", SQL: "SELECT Country, COUNT(*) AS customers FROM Customer GROUP BY Country ORDER BY customers DESC LIMIT 5"},
		}
	case "postgres":
		return []goldenQuery{
			{ID: "album_count", Name: "Album Count", SQL: "SELECT COUNT(*) AS album_count FROM album"},
			{ID: "top_long_tracks", Name: "Top 5 Longest Tracks", SQL: "SELECT name, milliseconds FROM track ORDER BY milliseconds DESC LIMIT 5"},
			{ID: "tracks_by_artist", Name: "Top Artists by Tracks", SQL: "SELECT ar.name AS artist, COUNT(t.track_id) AS tracks FROM track t JOIN album al ON t.album_id = al.album_id JOIN artist ar ON al.artist_id = ar.artist_id GROUP BY ar.name ORDER BY tracks DESC LIMIT 5"},
			{ID: "customers_by_country", Name: "Customers by Country", SQL: "SELECT country, COUNT(*) AS customers FROM customer GROUP BY country ORDER BY customers DESC LIMIT 5"},
		}
	case "sqlserver":
		return []goldenQuery{
			{ID: "album_count", Name: "Album Count", SQL: "SELECT COUNT(*) AS album_count FROM Album"},
			{ID: "top_long_tracks", Name: "Top 5 Longest Tracks", SQL: "SELECT TOP 5 Name, Milliseconds FROM Track ORDER BY Milliseconds DESC"},
			{ID: "tracks_by_artist", Name: "Top Artists by Tracks", SQL: "SELECT TOP 5 ar.Name AS artist, COUNT(t.TrackId) AS tracks FROM Track t JOIN Album al ON t.AlbumId = al.AlbumId JOIN Artist ar ON al.ArtistId = ar.ArtistId GROUP BY ar.Name ORDER BY tracks DESC"},
			{ID: "customers_by_country", Name: "Customers by Country", SQL: "SELECT TOP 5 Country, COUNT(*) AS customers FROM Customer GROUP BY Country ORDER BY customers DESC"},
		}
	default:
		return []goldenQuery{
			{ID: "album_count", Name: "Album Count", SQL: "SELECT COUNT(*) AS album_count FROM album"},
			{ID: "top_long_tracks", Name: "Top 5 Longest Tracks", SQL: "SELECT name, milliseconds FROM track ORDER BY milliseconds DESC LIMIT 5"},
			{ID: "tracks_by_artist", Name: "Top Artists by Tracks", SQL: "SELECT ar.name AS artist, COUNT(t.track_id) AS tracks FROM track t JOIN album al ON t.album_id = al.album_id JOIN artist ar ON al.artist_id = ar.artist_id GROUP BY ar.name ORDER BY tracks DESC LIMIT 5"},
			{ID: "customers_by_country", Name: "Customers by Country", SQL: "SELECT country, COUNT(*) AS customers FROM customer GROUP BY country ORDER BY customers DESC LIMIT 5"},
		}
	}
}

func captureGoldenForQueryWithConfig(dbConfig database.DatabaseConfig, q goldenQuery, runs int) (*goldenFixture, error) {
	fx := &goldenFixture{QueryID: q.ID, Name: q.Name, SQL: q.SQL}

	// One-time prepare to capture columns/rows from first successful run
	for i := 0; i < runs; i++ {
		startConnect := time.Now()
		db, err := openDatabaseConnection(dbConfig)
		if err != nil {
			return nil, fmt.Errorf("open db failed: %w", err)
		}
		// Ping to ensure the connection is ready
		_ = db.Ping()
		connectUs := time.Since(startConnect).Microseconds()

		startQuery := time.Now()
		rows, err := db.Query(q.SQL)
		if err != nil {
			_ = db.Close()
			fx.Runs = append(fx.Runs, goldenRunMetrics{ConnectUs: connectUs, QueryUs: 0, Rows: 0})
			return fx, fmt.Errorf("query failed for %s: %w", q.ID, err)
		}

		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			_ = db.Close()
			return nil, fmt.Errorf("get columns failed: %w", err)
		}

		var resultRows [][]interface{}
		rowCount := 0
		for rows.Next() {
			values := make([]interface{}, len(cols))
			ptrs := make([]interface{}, len(cols))
			for i := range values {
				ptrs[i] = &values[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				_ = db.Close()
				return nil, fmt.Errorf("scan row failed: %w", err)
			}
			resultRows = append(resultRows, values)
			rowCount++
		}
		queryUs := time.Since(startQuery).Microseconds()
		rows.Close()
		_ = db.Close()

		fx.Runs = append(fx.Runs, goldenRunMetrics{ConnectUs: connectUs, QueryUs: queryUs, Rows: rowCount})

		// Capture canonical columns/rows from the first run only
		if i == 0 {
			fx.Columns = cols
			fx.Rows = resultRows
			fx.RowCount = rowCount
		}
	}

	return fx, nil
}

func percentile(samples []int64, p int) float64 {
	if len(samples) == 0 {
		return 0
	}
	vals := make([]int64, len(samples))
	copy(vals, samples)
	sort.Slice(vals, func(i, j int) bool { return vals[i] < vals[j] })
	idx := (len(vals)*p+99)/100 - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(vals) {
		idx = len(vals) - 1
	}
	return float64(vals[idx])
}

func writeJSON(path string, v interface{}) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func sanitizeFilename(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "/", "-")
	return s
}

func openDatabaseConnection(dbConfig database.DatabaseConfig) (*sql.DB, error) {
	var driverName string
	var dataSourceName string

	switch dbConfig.Type {
	case "sqlite":
		driverName = "sqlite3"
		dataSourceName = dbConfig.Path

	case "mysql":
		driverName = "mysql"
		port := dbConfig.Port
		if port == 0 {
			port = 3306
		}
		dataSourceName = fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true",
			dbConfig.Username, dbConfig.Password, dbConfig.Host, port, dbConfig.Database)

	case "postgres":
		driverName = "postgres"
		port := dbConfig.Port
		if port == 0 {
			port = 5432
		}
		sslMode := dbConfig.SSLMode
		if sslMode == "" {
			sslMode = "disable"
		}
		dataSourceName = fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
			dbConfig.Host, port, dbConfig.Username, dbConfig.Password, dbConfig.Database, sslMode)

	case "sqlserver":
		driverName = "sqlserver"
		port := dbConfig.Port
		if port == 0 {
			port = 1433
		}
		dataSourceName = fmt.Sprintf("server=%s;port=%d;user id=%s;password=%s;database=%s;encrypt=false;trustServerCertificate=true",
			dbConfig.Host, port, dbConfig.Username, dbConfig.Password, dbConfig.Database)

	default:
		return nil, fmt.Errorf("unsupported database type: %s", dbConfig.Type)
	}

	return sql.Open(driverName, dataSourceName)
}
