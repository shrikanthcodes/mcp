-- MySQL Test Queries for E-commerce Database

-- Basic table listing
SELECT TABLE_NAME, TABLE_ROWS 
FROM information_schema.tables 
WHERE table_schema = DATABASE()
ORDER BY TABLE_NAME;

-- Product catalog with categories
SELECT 
    p.name as product_name,
    c.name as category,
    p.price,
    p.stock_quantity,
    p.is_active
FROM products p
JOIN categories c ON p.category_id = c.id
ORDER BY c.name, p.name;

-- Customer order summary
SELECT 
    CONCAT(cu.first_name, ' ', cu.last_name) as customer_name,
    cu.email,
    COUNT(o.id) as total_orders,
    SUM(o.total_amount) as total_spent,
    MAX(o.order_date) as last_order_date
FROM customers cu
LEFT JOIN orders o ON cu.id = o.customer_id
GROUP BY cu.id, cu.first_name, cu.last_name, cu.email
ORDER BY total_spent DESC;

-- Top selling products
SELECT 
    p.name as product_name,
    SUM(oi.quantity) as total_sold,
    SUM(oi.quantity * oi.unit_price) as total_revenue
FROM products p
JOIN order_items oi ON p.id = oi.product_id
JOIN orders o ON oi.order_id = o.id
WHERE o.status != 'cancelled'
GROUP BY p.id, p.name
ORDER BY total_revenue DESC
LIMIT 10;

-- Monthly sales trend
SELECT 
    DATE_FORMAT(o.order_date, '%Y-%m') as month,
    COUNT(o.id) as orders_count,
    SUM(o.total_amount) as monthly_revenue,
    AVG(o.total_amount) as avg_order_value
FROM orders o
WHERE o.status != 'cancelled'
GROUP BY DATE_FORMAT(o.order_date, '%Y-%m')
ORDER BY month DESC;

-- Customer segments by spending
SELECT 
    CASE 
        WHEN total_spent >= 1000 THEN 'High Value'
        WHEN total_spent >= 500 THEN 'Medium Value'
        WHEN total_spent >= 100 THEN 'Low Value'
        ELSE 'New Customer'
    END as segment,
    COUNT(*) as customer_count,
    AVG(total_spent) as avg_spent_per_customer
FROM (
    SELECT 
        c.id,
        COALESCE(SUM(o.total_amount), 0) as total_spent
    FROM customers c
    LEFT JOIN orders o ON c.id = o.customer_id AND o.status != 'cancelled'
    GROUP BY c.id
) customer_spending
GROUP BY segment
ORDER BY avg_spent_per_customer DESC;