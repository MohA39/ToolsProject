package mysqlstore

// Every query uses ? placeholders, so user input is never concatenated into SQL.

const qInsertUser = `INSERT INTO users (name, email, phone, password_hash, role, created_at) VALUES (?, ?, ?, ?, ?, ?)`

const qUserByEmail = `SELECT id, name, email, phone, password_hash, role, is_active, created_at FROM users WHERE email = ?`

const qInsertOrder = `INSERT INTO orders (user_id, pickup_location, dropoff_location, package_details, delivery_time, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

const qInsertHistory = `INSERT INTO order_status_history (order_id, previous_status, new_status, changed_by, changed_at) VALUES (?, ?, ?, ?, ?)`

const qOrdersByUser = `SELECT o.id, o.user_id, o.courier_id, c.name, c.phone, o.pickup_location, o.dropoff_location, o.package_details, o.delivery_time, o.status, o.created_at, o.updated_at FROM orders o LEFT JOIN users c ON c.id = o.courier_id WHERE o.user_id = ? ORDER BY o.created_at DESC, o.id DESC`

const qOrderByID = `SELECT o.id, o.user_id, o.courier_id, c.name, c.phone, o.pickup_location, o.dropoff_location, o.package_details, o.delivery_time, o.status, o.created_at, o.updated_at FROM orders o LEFT JOIN users c ON c.id = o.courier_id WHERE o.id = ?`

// The status check lives inside the UPDATE so cancelling is atomic.
const qCancelPending = `UPDATE orders SET status = ?, updated_at = ? WHERE id = ? AND user_id = ? AND status = ?`
