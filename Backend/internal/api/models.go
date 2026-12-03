package api

import "time"

const (
	Pending   = "PENDING"
	PickedUp  = "PICKED_UP"
	InTransit = "IN_TRANSIT"
	Delivered = "DELIVERED"
	Cancelled = "CANCELLED"
)

func validStatus(status string) bool {
	switch status {
	case Pending, PickedUp, InTransit, Delivered, Cancelled:
		return true
	}
	return false
}

func validTransition(from, to string) bool {
	return (from == Pending && to == PickedUp) ||
		(from == PickedUp && to == InTransit) ||
		(from == InTransit && to == Delivered)
}

func terminal(status string) bool {
	return status == Delivered || status == Cancelled
}

type User struct {
	ID   int64
	Role string
}

type Order struct {
	ID               int64     `json:"id"`
	UserID           int64     `json:"user_id"`
	CourierID        *int64    `json:"courier_id"`
	PickupLocation   string    `json:"pickup_location"`
	DropoffLocation  string    `json:"dropoff_location"`
	PackageDetails   string    `json:"package_details"`
	DeliveryTime     time.Time `json:"delivery_time"`
	Status           string    `json:"status"`
	AssignmentStatus string    `json:"assignment_status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

const orderColumns = `id, user_id, courier_id, pickup_location, dropoff_location,
	package_details, delivery_time, status, assignment_status, created_at, updated_at`

type scanner interface {
	Scan(...any) error
}

func scanOrder(row scanner) (Order, error) {
	var order Order
	err := row.Scan(&order.ID, &order.UserID, &order.CourierID, &order.PickupLocation,
		&order.DropoffLocation, &order.PackageDetails, &order.DeliveryTime, &order.Status,
		&order.AssignmentStatus, &order.CreatedAt, &order.UpdatedAt)
	return order, err
}
