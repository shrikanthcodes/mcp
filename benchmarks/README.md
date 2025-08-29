# MCPDB Benchmarks

Performance testing and database benchmarks for MCPDB.

## Structure

```
benchmarks/
├── README.md                    # This file
├── performance_test.go         # Go benchmark tests
└── scripts/                    # Database setup scripts
    ├── mysql/
    │   └── chinook.sql         # MySQL Chinook setup
    ├── postgres/
    │   └── chinook.sql         # PostgreSQL Chinook setup
    └── sqlserver/
        └── chinook.sql         # SQL Server Chinook setup
```

## Usage

### Running Benchmarks
```bash
# Run Go benchmarks
go test -bench=. ./benchmarks/

# Run database performance tests
go test -v ./benchmarks/
```

### Database Setup
The SQL scripts in `scripts/` directory are used to set up the Chinook sample database
for performance testing across different database providers.

These scripts are sourced from the [Chinook Database](https://github.com/lerocha/chinook-database) project.