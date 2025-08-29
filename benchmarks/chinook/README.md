Place Chinook SQL here for imports via docker exec:

- Postgres SQL: `benchmarks/chinook/postgres/chinook.sql`
- MySQL SQL: `benchmarks/chinook/mysql/chinook.sql`

Example import commands (from repo root):

- Postgres:
  - `docker exec -i baseline-postgres psql -U postgres -d chinook -f /chinook/chinook.sql`

- MySQL:
  - `docker exec -i baseline-mysql mysql -uroot -ppassword chinook < benchmarks/chinook/mysql/chinook.sql`

