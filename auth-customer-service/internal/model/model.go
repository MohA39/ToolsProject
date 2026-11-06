// Package model holds the data types shared by the store and the handlers.
package model

import "time"

const (
	RoleUser    = "user"
	RoleCourier = "courier"
	RoleAdmin   = "admin"
)

const (
	StatusPending   = "PENDING"
	StatusPickedUp  = "PICKED_UP"
	StatusInTransit = "IN_TRANSIT"
	StatusDelivered = "DELIVERED"
	StatusCancelled = "CANCELLED"
)

type User struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	Role         string    `json:"role"`
	PasswordHash string    `json:"-"` // never leaves the server; empty for accounts without a password
	Disabled     bool      `json:"-"` // users.is_active = FALSE: the account may not log in
	CreatedAt    time.Time `json:"created_at"`
}

// CourierInfo is the part of a courier's profile shown on an order.
type CourierInfo struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

type Order struct {
	ID              int64        `json:"id"`
	UserID          int64        `json:"user_id"`
	CourierID       *int64       `json:"-"`
	Courier         *CourierInfo `json:"courier"` // null until a courier is assigned
	PickupLocation  string       `json:"pickup_location"`
	DropoffLocation string       `json:"dropoff_location"`
	PackageDetails  string       `json:"package_details"`
	DeliveryTime    time.Time    `json:"delivery_time"`
	Status          string       `json:"status"`
	CreatedAt       time.Time    `json:"created_at"`
	UpdatedAt       time.Time    `json:"updated_at"`
}
