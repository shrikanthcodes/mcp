SELECT country, COUNT(*) as customer_count
FROM customers
WHERE country IS NOT NULL
GROUP BY country
ORDER BY customer_count DESC
LIMIT 200