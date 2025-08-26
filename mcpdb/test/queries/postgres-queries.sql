-- PostgreSQL Test Queries for HR/Analytics Database

-- Basic table information with row counts
SELECT 
    schemaname,
    tablename,
    n_tup_ins as rows_inserted,
    n_tup_upd as rows_updated,
    n_tup_del as rows_deleted
FROM pg_stat_user_tables
ORDER BY tablename;

-- Department overview with budgets and headcount
SELECT 
    d.name as department,
    d.budget,
    COUNT(e.id) as employee_count,
    ROUND(AVG(e.salary), 2) as avg_salary,
    CONCAT(mgr.first_name, ' ', mgr.last_name) as manager
FROM departments d
LEFT JOIN employees e ON d.id = e.department_id AND e.is_active = TRUE
LEFT JOIN employees mgr ON d.manager_id = mgr.id
GROUP BY d.id, d.name, d.budget, mgr.first_name, mgr.last_name
ORDER BY d.budget DESC;

-- Employee utilization over last 30 days
SELECT 
    e.employee_id,
    CONCAT(e.first_name, ' ', e.last_name) as full_name,
    d.name as department,
    e.position,
    ROUND(employee_utilization(e.id, CURRENT_DATE - INTERVAL '30 days', CURRENT_DATE), 2) as utilization_percent,
    COUNT(DISTINCT te.project_id) as active_projects
FROM employees e
JOIN departments d ON e.department_id = d.id
LEFT JOIN time_entries te ON e.id = te.employee_id 
    AND te.work_date >= CURRENT_DATE - INTERVAL '30 days'
WHERE e.is_active = TRUE
GROUP BY e.id, e.employee_id, e.first_name, e.last_name, d.name, e.position
ORDER BY utilization_percent DESC;

-- Project status and resource allocation
SELECT 
    p.name as project_name,
    p.status,
    d.name as department,
    p.budget,
    COUNT(DISTINCT te.employee_id) as team_size,
    COALESCE(SUM(te.hours_worked), 0) as total_hours_logged,
    ROUND(COALESCE(SUM(te.hours_worked), 0) * 75.0, 2) as estimated_cost, -- $75/hour average
    CASE 
        WHEN p.budget > 0 THEN ROUND((COALESCE(SUM(te.hours_worked), 0) * 75.0 / p.budget * 100), 2)
        ELSE 0 
    END as budget_utilization_percent
FROM projects p
JOIN departments d ON p.department_id = d.id
LEFT JOIN time_entries te ON p.id = te.project_id
GROUP BY p.id, p.name, p.status, d.name, p.budget
ORDER BY p.status, budget_utilization_percent DESC;

-- Employee performance and review summary
SELECT 
    e.employee_id,
    CONCAT(e.first_name, ' ', e.last_name) as employee_name,
    d.name as department,
    e.salary,
    EXTRACT(YEAR FROM AGE(CURRENT_DATE, e.hire_date)) as years_employed,
    COUNT(pr.id) as review_count,
    ROUND(AVG(pr.rating), 2) as avg_rating,
    MAX(pr.review_date) as last_review_date
FROM employees e
JOIN departments d ON e.department_id = d.id
LEFT JOIN performance_reviews pr ON e.id = pr.employee_id
WHERE e.is_active = TRUE
GROUP BY e.id, e.employee_id, e.first_name, e.last_name, d.name, e.salary, e.hire_date
ORDER BY avg_rating DESC NULLS LAST, years_employed DESC;

-- Monthly time tracking trends
SELECT 
    TO_CHAR(te.work_date, 'YYYY-MM') as month,
    COUNT(DISTINCT te.employee_id) as active_employees,
    COUNT(DISTINCT te.project_id) as active_projects,
    ROUND(SUM(te.hours_worked), 2) as total_hours,
    ROUND(AVG(te.hours_worked), 2) as avg_hours_per_entry,
    ROUND(SUM(CASE WHEN te.billable THEN te.hours_worked ELSE 0 END) / NULLIF(SUM(te.hours_worked), 0) * 100, 2) as billable_percentage
FROM time_entries te
WHERE te.work_date >= CURRENT_DATE - INTERVAL '6 months'
GROUP BY TO_CHAR(te.work_date, 'YYYY-MM')
ORDER BY month DESC;

-- Department productivity comparison
SELECT 
    d.name as department,
    COUNT(DISTINCT e.id) as employee_count,
    COUNT(DISTINCT p.id) as project_count,
    COALESCE(SUM(te.hours_worked), 0) as total_hours,
    ROUND(COALESCE(SUM(te.hours_worked), 0) / NULLIF(COUNT(DISTINCT e.id), 0), 2) as avg_hours_per_employee,
    COUNT(DISTINCT CASE WHEN p.status = 'completed' THEN p.id END) as completed_projects,
    ROUND(
        COUNT(DISTINCT CASE WHEN p.status = 'completed' THEN p.id END)::DECIMAL / 
        NULLIF(COUNT(DISTINCT p.id), 0) * 100, 2
    ) as project_completion_rate
FROM departments d
LEFT JOIN employees e ON d.id = e.department_id AND e.is_active = TRUE
LEFT JOIN projects p ON d.id = p.department_id
LEFT JOIN time_entries te ON e.id = te.employee_id 
    AND te.work_date >= CURRENT_DATE - INTERVAL '90 days'
GROUP BY d.id, d.name
ORDER BY avg_hours_per_employee DESC;