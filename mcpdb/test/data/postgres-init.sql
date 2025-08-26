-- PostgreSQL Test Database Initialization Script

-- Create tables with sample analytics/reporting data
CREATE TABLE departments (
    id SERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL UNIQUE,
    budget DECIMAL(12,2),
    manager_id INTEGER,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE TABLE employees (
    id SERIAL PRIMARY KEY,
    employee_id VARCHAR(10) UNIQUE NOT NULL,
    first_name VARCHAR(100) NOT NULL,
    last_name VARCHAR(100) NOT NULL,
    email VARCHAR(255) UNIQUE NOT NULL,
    department_id INTEGER REFERENCES departments(id),
    position VARCHAR(100),
    salary DECIMAL(10,2),
    hire_date DATE,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE TABLE projects (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    start_date DATE,
    end_date DATE,
    budget DECIMAL(12,2),
    status VARCHAR(20) CHECK (status IN ('planning', 'active', 'on_hold', 'completed', 'cancelled')),
    department_id INTEGER REFERENCES departments(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE TABLE time_entries (
    id SERIAL PRIMARY KEY,
    employee_id INTEGER REFERENCES employees(id),
    project_id INTEGER REFERENCES projects(id),
    work_date DATE NOT NULL,
    hours_worked DECIMAL(4,2) NOT NULL CHECK (hours_worked > 0 AND hours_worked <= 24),
    description TEXT,
    billable BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE TABLE performance_reviews (
    id SERIAL PRIMARY KEY,
    employee_id INTEGER REFERENCES employees(id),
    reviewer_id INTEGER REFERENCES employees(id),
    review_date DATE NOT NULL,
    rating INTEGER CHECK (rating >= 1 AND rating <= 5),
    goals TEXT,
    feedback TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Add foreign key for manager_id after employees table exists
ALTER TABLE departments 
ADD CONSTRAINT fk_manager 
FOREIGN KEY (manager_id) REFERENCES employees(id);

-- Insert sample data
INSERT INTO departments (name, budget) VALUES
('Engineering', 2500000.00),
('Marketing', 800000.00),
('Sales', 1200000.00),
('Human Resources', 600000.00),
('Finance', 750000.00),
('Operations', 900000.00);

INSERT INTO employees (employee_id, first_name, last_name, email, department_id, position, salary, hire_date) VALUES
('EMP001', 'Alice', 'Johnson', 'alice.johnson@company.com', 1, 'Senior Software Engineer', 95000.00, '2020-03-15'),
('EMP002', 'Bob', 'Smith', 'bob.smith@company.com', 1, 'DevOps Engineer', 88000.00, '2019-07-22'),
('EMP003', 'Carol', 'Williams', 'carol.williams@company.com', 1, 'Software Engineer', 78000.00, '2021-01-10'),
('EMP004', 'David', 'Brown', 'david.brown@company.com', 1, 'Principal Engineer', 120000.00, '2018-05-01'),
('EMP005', 'Emma', 'Davis', 'emma.davis@company.com', 2, 'Marketing Manager', 85000.00, '2019-09-12'),
('EMP006', 'Frank', 'Miller', 'frank.miller@company.com', 2, 'Content Specialist', 55000.00, '2021-06-15'),
('EMP007', 'Grace', 'Wilson', 'grace.wilson@company.com', 3, 'Sales Manager', 92000.00, '2018-11-08'),
('EMP008', 'Henry', 'Moore', 'henry.moore@company.com', 3, 'Account Executive', 68000.00, '2020-02-20'),
('EMP009', 'Iris', 'Taylor', 'iris.taylor@company.com', 4, 'HR Director', 98000.00, '2017-08-14'),
('EMP010', 'Jack', 'Anderson', 'jack.anderson@company.com', 5, 'Financial Analyst', 72000.00, '2020-10-05'),
('EMP011', 'Kate', 'Thomas', 'kate.thomas@company.com', 6, 'Operations Manager', 87000.00, '2019-04-18'),
('EMP012', 'Liam', 'Jackson', 'liam.jackson@company.com', 1, 'Junior Developer', 62000.00, '2022-03-01');

-- Update departments with manager IDs
UPDATE departments SET manager_id = 4 WHERE name = 'Engineering';
UPDATE departments SET manager_id = 5 WHERE name = 'Marketing';
UPDATE departments SET manager_id = 7 WHERE name = 'Sales';
UPDATE departments SET manager_id = 9 WHERE name = 'Human Resources';
UPDATE departments SET manager_id = 10 WHERE name = 'Finance';
UPDATE departments SET manager_id = 11 WHERE name = 'Operations';

INSERT INTO projects (name, description, start_date, end_date, budget, status, department_id) VALUES
('Website Redesign', 'Complete overhaul of company website', '2023-01-01', '2023-06-30', 150000.00, 'completed', 1),
('Mobile App Development', 'Native iOS and Android applications', '2023-03-15', '2024-02-15', 300000.00, 'active', 1),
('Marketing Campaign Q2', 'Spring product launch campaign', '2023-04-01', '2023-06-30', 75000.00, 'completed', 2),
('CRM Implementation', 'Deploy new customer relationship management system', '2023-02-01', '2023-12-31', 200000.00, 'active', 3),
('Cloud Migration', 'Migrate infrastructure to cloud platform', '2023-05-01', '2024-03-01', 180000.00, 'active', 1),
('Employee Training Program', 'Comprehensive skills development program', '2023-01-01', '2023-12-31', 50000.00, 'active', 4);

-- Generate time entries for the last 3 months
INSERT INTO time_entries (employee_id, project_id, work_date, hours_worked, description, billable)
SELECT 
    e.id,
    p.id,
    d.work_date,
    (RANDOM() * 6 + 2)::DECIMAL(4,2), -- Random hours between 2-8
    'Project work on ' || p.name,
    CASE WHEN RANDOM() > 0.2 THEN TRUE ELSE FALSE END
FROM employees e
CROSS JOIN projects p
CROSS JOIN (
    SELECT generate_series(
        CURRENT_DATE - INTERVAL '90 days',
        CURRENT_DATE - INTERVAL '1 day',
        '1 day'::INTERVAL
    )::DATE AS work_date
) d
WHERE 
    e.department_id = p.department_id
    AND EXTRACT(DOW FROM d.work_date) NOT IN (0, 6) -- Skip weekends
    AND RANDOM() > 0.3 -- Only 70% chance of working on any given project/day
    AND p.status = 'active';

INSERT INTO performance_reviews (employee_id, reviewer_id, review_date, rating, goals, feedback) VALUES
(1, 4, '2023-03-15', 4, 'Lead junior developers, improve code review process', 'Excellent technical skills, good mentorship potential'),
(2, 4, '2023-02-28', 5, 'Expand DevOps automation, train team on new tools', 'Outstanding performance, critical team member'),
(3, 4, '2023-04-10', 3, 'Improve testing practices, work on communication skills', 'Good technical progress, needs to be more proactive'),
(5, 5, '2023-01-20', 4, 'Develop marketing analytics skills, lead campaign planning', 'Strong strategic thinking, effective campaign execution'),
(7, 7, '2023-05-15', 5, 'Expand client base, mentor junior sales staff', 'Exceptional results, consistently exceeds targets'),
(8, 7, '2023-06-01', 4, 'Improve presentation skills, focus on larger accounts', 'Solid performance, good client relationships');

-- Create useful views and functions
CREATE VIEW employee_summary AS
SELECT 
    e.employee_id,
    CONCAT(e.first_name, ' ', e.last_name) as full_name,
    e.email,
    d.name as department,
    e.position,
    e.salary,
    e.hire_date,
    EXTRACT(YEAR FROM AGE(CURRENT_DATE, e.hire_date)) as years_employed
FROM employees e
JOIN departments d ON e.department_id = d.id
WHERE e.is_active = TRUE;

CREATE VIEW project_hours_summary AS
SELECT 
    p.name as project_name,
    p.status,
    d.name as department,
    COUNT(DISTINCT te.employee_id) as team_size,
    COALESCE(SUM(te.hours_worked), 0) as total_hours,
    COALESCE(SUM(CASE WHEN te.billable THEN te.hours_worked ELSE 0 END), 0) as billable_hours,
    p.budget
FROM projects p
JOIN departments d ON p.department_id = d.id
LEFT JOIN time_entries te ON p.id = te.project_id
GROUP BY p.id, p.name, p.status, d.name, p.budget;

-- Create a function to calculate employee utilization
CREATE OR REPLACE FUNCTION employee_utilization(emp_id INTEGER, start_date DATE, end_date DATE)
RETURNS DECIMAL(5,2) AS $$
DECLARE
    total_hours DECIMAL(10,2);
    business_days INTEGER;
    expected_hours DECIMAL(10,2);
BEGIN
    -- Calculate total hours worked
    SELECT COALESCE(SUM(hours_worked), 0) INTO total_hours
    FROM time_entries
    WHERE employee_id = emp_id 
    AND work_date BETWEEN start_date AND end_date;
    
    -- Calculate business days
    SELECT COUNT(*) INTO business_days
    FROM generate_series(start_date, end_date, '1 day'::INTERVAL) AS d
    WHERE EXTRACT(DOW FROM d) NOT IN (0, 6);
    
    expected_hours := business_days * 8.0; -- 8 hours per business day
    
    IF expected_hours = 0 THEN
        RETURN 0;
    END IF;
    
    RETURN (total_hours / expected_hours * 100);
END;
$$ LANGUAGE plpgsql;

-- Create indexes for better performance
CREATE INDEX idx_time_entries_employee_date ON time_entries(employee_id, work_date);
CREATE INDEX idx_time_entries_project_date ON time_entries(project_id, work_date);
CREATE INDEX idx_employees_department ON employees(department_id);
CREATE INDEX idx_projects_department ON projects(department_id);