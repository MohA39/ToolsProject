package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"package-tracker/auth-customer-service/internal/apperr"
	"package-tracker/auth-customer-service/internal/httpx"
	"package-tracker/auth-customer-service/internal/identity"
	"package-tracker/auth-customer-service/internal/model"
	"package-tracker/auth-customer-service/internal/store"
)

// CreateOrder implements POST /api/orders (feature #4).
func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.caller(r)
	if err != nil {
		return err
	}
	var req createOrderRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	in, fields := validateCreateOrder(req, h.now())
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}

	order := &model.Order{
		UserID:          caller.UserID,
		PickupLocation:  in.Pickup,
		DropoffLocation: in.Dropoff,
		PackageDetails:  in.Package,
		DeliveryTime:    in.DeliveryTime,
		Status:          model.StatusPending,
	}
	if err := h.orders.Create(r.Context(), order); err != nil {
		return err
	}
	httpx.OK(w, http.StatusCreated, order)
	return nil
}

// MyOrders implements GET /api/orders/my-orders (feature #5).
func (h *Handler) MyOrders(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.caller(r)
	if err != nil {
		return err
	}
	orders, err := h.orders.ListByUser(r.Context(), caller.UserID)
	if err != nil {
		return err
	}
	if orders == nil {
		orders = []model.Order{} // serialise as [] rather than null
	}
	httpx.OK(w, http.StatusOK, orders)
	return nil
}

// GetOrder implements GET /api/orders/{id} (feature #6, details).
func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.caller(r)
	if err != nil {
		return err
	}
	order, err := h.loadOrder(r)
	if err != nil {
		return err
	}
	if !canView(caller, order) {
		return apperr.Forbidden("You do not have access to this order.")
	}
	httpx.OK(w, http.StatusOK, order)
	return nil
}

// CancelOrder implements POST /api/orders/{id}/cancel (feature #6, cancel).
func (h *Handler) CancelOrder(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.caller(r)
	if err != nil {
		return err
	}
	order, err := h.loadOrder(r)
	if err != nil {
		return err
	}
	if order.UserID != caller.UserID {
		return apperr.Forbidden("You can only cancel your own orders.")
	}
	if order.Status != model.StatusPending {
		return apperr.Conflict("ORDER_NOT_CANCELLABLE",
			fmt.Sprintf("Only PENDING orders can be cancelled (this order is %s).", order.Status))
	}

	// The store re-checks the status inside the UPDATE, so a courier who picks
	// the order up between the check above and this call still wins the race.
	if err := h.orders.CancelPending(r.Context(), order.ID, caller.UserID); err != nil {
		if errors.Is(err, store.ErrNotCancellable) {
			return apperr.Conflict("ORDER_NOT_CANCELLABLE",
				"The order status changed and it can no longer be cancelled.")
		}
		if errors.Is(err, store.ErrNotFound) {
			return apperr.NotFound("ORDER_NOT_FOUND", "Order not found.")
		}
		return err
	}
	order.Status = model.StatusCancelled
	order.UpdatedAt = h.now().UTC().Truncate(time.Second)
	httpx.OK(w, http.StatusOK, order)
	return nil
}

// loadOrder reads {id} from the path and fetches that order.
func (h *Handler) loadOrder(r *http.Request) (*model.Order, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return nil, apperr.BadRequest("INVALID_ID", "Order id must be a positive whole number.")
	}
	order, err := h.orders.GetByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, apperr.NotFound("ORDER_NOT_FOUND", "Order not found.")
	}
	return order, err
}

// canView: the customer who placed the order, the courier it is assigned to,
// and admins may read it.
func canView(c identity.Identity, o *model.Order) bool {
	switch {
	case c.Role == model.RoleAdmin:
		return true
	case o.UserID == c.UserID:
		return true
	case c.Role == model.RoleCourier && o.CourierID != nil && *o.CourierID == c.UserID:
		return true
	}
	return false
}
