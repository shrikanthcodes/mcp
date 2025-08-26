-- MySQL Test Database Initialization Script
USE testdb;

-- Create tables with sample e-commerce data
CREATE TABLE categories (
    id INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    description TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE products (
    id INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    price DECIMAL(10,2) NOT NULL,
    category_id INT,
    stock_quantity INT DEFAULT 0,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    FOREIGN KEY (category_id) REFERENCES categories(id)
);

CREATE TABLE customers (
    id INT AUTO_INCREMENT PRIMARY KEY,
    first_name VARCHAR(100) NOT NULL,
    last_name VARCHAR(100) NOT NULL,
    email VARCHAR(255) UNIQUE NOT NULL,
    phone VARCHAR(20),
    address TEXT,
    city VARCHAR(100),
    country VARCHAR(100) DEFAULT 'USA',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE orders (
    id INT AUTO_INCREMENT PRIMARY KEY,
    customer_id INT NOT NULL,
    order_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    total_amount DECIMAL(10,2) NOT NULL,
    status ENUM('pending', 'processing', 'shipped', 'delivered', 'cancelled') DEFAULT 'pending',
    shipping_address TEXT,
    FOREIGN KEY (customer_id) REFERENCES customers(id)
);

CREATE TABLE order_items (
    id INT AUTO_INCREMENT PRIMARY KEY,
    order_id INT NOT NULL,
    product_id INT NOT NULL,
    quantity INT NOT NULL DEFAULT 1,
    unit_price DECIMAL(10,2) NOT NULL,
    FOREIGN KEY (order_id) REFERENCES orders(id),
    FOREIGN KEY (product_id) REFERENCES products(id)
);

-- Insert sample data
INSERT INTO categories (name, description) VALUES
('Electronics', 'Electronic devices and gadgets'),
('Books', 'Books and educational materials'),
('Clothing', 'Apparel and accessories'),
('Home & Garden', 'Home improvement and garden supplies'),
('Sports', 'Sports equipment and outdoor gear');

INSERT INTO products (name, description, price, category_id, stock_quantity) VALUES
('Laptop Pro 15"', 'High-performance laptop with 16GB RAM', 1299.99, 1, 25),
('Wireless Headphones', 'Noise-canceling bluetooth headphones', 199.99, 1, 50),
('Programming Book', 'Learn advanced programming concepts', 49.99, 2, 100),
('Fiction Novel', 'Bestselling mystery thriller', 14.99, 2, 200),
('Cotton T-Shirt', 'Comfortable cotton t-shirt', 19.99, 3, 150),
('Denim Jeans', 'Classic fit denim jeans', 79.99, 3, 75),
('Garden Hose', '50ft expandable garden hose', 39.99, 4, 30),
('LED Desk Lamp', 'Adjustable LED desk lamp', 89.99, 4, 40),
('Tennis Racket', 'Professional tennis racket', 129.99, 5, 20),
('Running Shoes', 'Lightweight running shoes', 159.99, 5, 60);

INSERT INTO customers (first_name, last_name, email, phone, address, city, country) VALUES
('John', 'Smith', 'john.smith@email.com', '555-0101', '123 Main St', 'New York', 'USA'),
('Sarah', 'Johnson', 'sarah.johnson@email.com', '555-0102', '456 Oak Ave', 'Los Angeles', 'USA'),
('Michael', 'Brown', 'michael.brown@email.com', '555-0103', '789 Pine Rd', 'Chicago', 'USA'),
('Emily', 'Davis', 'emily.davis@email.com', '555-0104', '321 Elm St', 'Houston', 'USA'),
('David', 'Wilson', 'david.wilson@email.com', '555-0105', '654 Maple Dr', 'Phoenix', 'USA'),
('Lisa', 'Anderson', 'lisa.anderson@email.com', '555-0106', '987 Cedar Ln', 'Philadelphia', 'USA'),
('Robert', 'Martinez', 'robert.martinez@email.com', '555-0107', '147 Birch Ave', 'San Antonio', 'USA'),
('Jennifer', 'Taylor', 'jennifer.taylor@email.com', '555-0108', '258 Spruce St', 'San Diego', 'USA');

INSERT INTO orders (customer_id, total_amount, status, shipping_address) VALUES
(1, 1319.98, 'delivered', '123 Main St, New York, USA'),
(2, 229.98, 'shipped', '456 Oak Ave, Los Angeles, USA'),
(3, 49.99, 'delivered', '789 Pine Rd, Chicago, USA'),
(4, 94.98, 'processing', '321 Elm St, Houston, USA'),
(5, 159.99, 'pending', '654 Maple Dr, Phoenix, USA'),
(6, 209.98, 'shipped', '987 Cedar Ln, Philadelphia, USA'),
(7, 39.99, 'delivered', '147 Birch Ave, San Antonio, USA'),
(8, 289.97, 'processing', '258 Spruce St, San Diego, USA');

INSERT INTO order_items (order_id, product_id, quantity, unit_price) VALUES
(1, 1, 1, 1299.99), -- John: Laptop
(1, 3, 1, 49.99),   -- John: Programming Book
(2, 2, 1, 199.99),  -- Sarah: Headphones
(2, 5, 1, 19.99),   -- Sarah: T-Shirt
(3, 3, 1, 49.99),   -- Michael: Programming Book
(4, 5, 2, 19.99),   -- Emily: 2x T-Shirts
(4, 4, 1, 14.99),   -- Emily: Novel
(4, 7, 1, 39.99),   -- Emily: Garden Hose
(5, 10, 1, 159.99), -- David: Running Shoes
(6, 6, 1, 79.99),   -- Lisa: Jeans
(6, 9, 1, 129.99),  -- Lisa: Tennis Racket
(7, 7, 1, 39.99),   -- Robert: Garden Hose
(8, 1, 1, 1299.99), -- Jennifer: Laptop
(8, 2, 1, 199.99),  -- Jennifer: Headphones
(8, 8, 1, 89.99);   -- Jennifer: Desk Lamp

-- Create some useful views
CREATE VIEW customer_orders AS
SELECT 
    c.id as customer_id,
    CONCAT(c.first_name, ' ', c.last_name) as customer_name,
    c.email,
    o.id as order_id,
    o.order_date,
    o.total_amount,
    o.status
FROM customers c
JOIN orders o ON c.id = o.customer_id;

CREATE VIEW product_sales AS
SELECT 
    p.id,
    p.name as product_name,
    cat.name as category,
    p.price,
    COALESCE(SUM(oi.quantity), 0) as total_sold,
    COALESCE(SUM(oi.quantity * oi.unit_price), 0) as total_revenue
FROM products p
LEFT JOIN categories cat ON p.category_id = cat.id
LEFT JOIN order_items oi ON p.id = oi.product_id
GROUP BY p.id, p.name, cat.name, p.price;