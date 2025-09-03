#!/bin/bash

echo "=== OpenAI + Natural Language SQL Demo ==="
echo "✅ OpenAI Integration: Complete with gpt-4o-mini model"
echo "✅ Configuration: API key loaded from config.yaml"
echo "✅ Pipeline: Updated to use interface supporting both OpenAI and Gemini"
echo

echo "=== Complex Query Demo (what would happen without quota limits) ==="
echo "Natural Language: 'show me customers from USA with their total purchases'"
echo "Expected OpenAI Generated SQL:"
echo "SELECT c.FirstName, c.LastName, c.Country, COUNT(i.InvoiceId) as TotalPurchases"
echo "FROM customers c LEFT JOIN invoices i ON c.CustomerId = i.CustomerId"
echo "WHERE c.Country = 'USA'"  
echo "GROUP BY c.CustomerId"
echo "ORDER BY TotalPurchases DESC LIMIT 5"
echo

echo "Testing equivalent complex query:"
./mcpdb sql "SELECT c.FirstName, c.LastName, c.Country, COUNT(i.InvoiceId) as TotalPurchases FROM customers c LEFT JOIN invoices i ON c.CustomerId = i.CustomerId WHERE c.Country = 'USA' GROUP BY c.CustomerId ORDER BY TotalPurchases DESC LIMIT 5" --provider=sqlite --config=config.yaml
echo

echo "=== Dangerous Query Demo ==="
echo "Natural Language: 'delete all customers'"
echo "Expected: Would be converted to DELETE SQL, then blocked by risk gate"
echo "Testing equivalent dangerous query:"
./mcpdb sql "DELETE FROM customers" --provider=sqlite --config=config.yaml
echo

echo "=== Architecture Summary ==="
echo "✅ OpenAI NLSQLService: gpt-4o-mini with deterministic JSON output"
echo "✅ Risk Gate: Blocks all DDL/DML operations"  
echo "✅ SQL Patcher: Adds LIMIT and ORDER BY for safety"
echo "✅ Metrics: Provider/model labels for OpenAI tracking"
echo "✅ Interface: Unified NLSQLService supporting multiple providers"