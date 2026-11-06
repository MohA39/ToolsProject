-- Shared schema for the Package Tracker backend (MySQL 8.0.16+).
--
-- This is the team's schema (ToolsProject/database/schema.sql) with
-- IF NOT EXISTS added, so this service can start against an empty database
-- or against one the team's docker compose already initialised. Keep the two
-- files in sync: if the team changes schema.sql, change this file the same way.
-- Timestamps are stored in UTC.

CREATE TABLE IF NOT EXISTS users (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    email VARCHAR(255) NOT NULL UNIQUE,
    phone VARCHAR(30) NOT NULL,
    password_hash VARCHAR(255) NULL,
    role ENUM('user', 'courier', 'admin') NOT NULL DEFAULT 'user',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    INDEX idx_users_role_active (role, is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS orders (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    courier_id BIGINT NULL,
    pickup_location VARCHAR(255) NOT NULL,
    dropoff_location VARCHAR(255) NOT NULL,
    package_details TEXT NOT NULL,
    delivery_time DATETIME(6) NOT NULL,
    status ENUM('PENDING', 'PICKED_UP', 'IN_TRANSIT', 'DELIVERED', 'CANCELLED') NOT NULL DEFAULT 'PENDING',
    assignment_status ENUM('UNASSIGNED', 'PENDING', 'ACCEPTED') NOT NULL DEFAULT 'UNASSIGNED',
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    FOREIGN KEY (user_id) REFERENCES users(id),
    FOREIGN KEY (courier_id) REFERENCES users(id),
    CONSTRAINT chk_order_assignment CHECK (
        (courier_id IS NULL AND assignment_status = 'UNASSIGNED') OR
        (courier_id IS NOT NULL AND assignment_status IN ('PENDING', 'ACCEPTED'))
    ),
    INDEX idx_orders_courier_status (courier_id, status),
    INDEX idx_orders_status (status),
    INDEX idx_orders_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- One row per status change (not for creation). Deleting an order deletes its history.
CREATE TABLE IF NOT EXISTS order_status_history (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    order_id BIGINT NOT NULL,
    previous_status ENUM('PENDING', 'PICKED_UP', 'IN_TRANSIT', 'DELIVERED', 'CANCELLED') NOT NULL,
    new_status ENUM('PENDING', 'PICKED_UP', 'IN_TRANSIT', 'DELIVERED', 'CANCELLED') NOT NULL,
    changed_by BIGINT NOT NULL,
    note VARCHAR(500) NOT NULL DEFAULT '',
    changed_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    FOREIGN KEY (order_id) REFERENCES orders(id) ON DELETE CASCADE,
    FOREIGN KEY (changed_by) REFERENCES users(id),
    INDEX idx_history_order (order_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
