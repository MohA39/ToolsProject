-- Demo accounts have no passwords. Use cmd/devtoken for local testing.
-- Registration and login are handled by Student 1.
INSERT INTO users (id, name, email, phone, role, is_active) VALUES
    (1, 'Demo Admin', 'admin@example.com', '01000000001', 'admin', TRUE),
    (2, 'Ahmed Courier', 'ahmed@example.com', '01000000002', 'courier', TRUE),
    (3, 'Mona Courier', 'mona@example.com', '01000000003', 'courier', TRUE),
    (4, 'Demo Merchant', 'merchant@example.com', '01000000004', 'user', TRUE),
    (5, 'Inactive Courier', 'inactive@example.com', '01000000005', 'courier', FALSE);

INSERT INTO orders (id, user_id, courier_id, pickup_location, dropoff_location, package_details, delivery_time, assignment_status) VALUES
    (1, 4, NULL, 'Nasr City, Cairo', 'Maadi, Cairo', 'Clothing, 1 kg', '2026-11-06 12:00:00', 'UNASSIGNED'),
    (2, 4, 2, 'Dokki, Giza', 'Heliopolis, Cairo', 'Books, 2 kg', '2026-11-06 14:00:00', 'PENDING'),
    (3, 4, 3, 'Zamalek, Cairo', 'New Cairo', 'Shoes, 1 kg', '2026-11-06 16:00:00', 'ACCEPTED');
