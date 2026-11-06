package handler

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"package-tracker/auth-customer-service/internal/model"
)

var (
	emailRe      = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	phoneRe      = regexp.MustCompile(`^\+?[0-9]{8,15}$`)
	phoneCleaner = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")
)

type registerRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type registerInput struct {
	Name, Email, Phone, Password, Role string
}

// validateRegister cleans the input and collects every problem at once so the
// frontend can show all field errors in a single round trip.
func validateRegister(req registerRequest) (registerInput, map[string]string) {
	fields := map[string]string{}

	name := strings.TrimSpace(req.Name)
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		fields["name"] = "is required"
	case n < 2 || n > 100:
		fields["name"] = "must be between 2 and 100 characters"
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	switch {
	case email == "":
		fields["email"] = "is required"
	case len(email) > 255 || !emailRe.MatchString(email):
		fields["email"] = "must be a valid email address"
	}

	phone := phoneCleaner.Replace(strings.TrimSpace(req.Phone))
	switch {
	case phone == "":
		fields["phone"] = "is required"
	case !phoneRe.MatchString(phone):
		fields["phone"] = "must be 8-15 digits, optionally starting with +"
	}

	if msg := checkPassword(req.Password); msg != "" {
		fields["password"] = msg
	}

	// Admin accounts cannot be created through the public registration endpoint.
	role := strings.ToLower(strings.TrimSpace(req.Role))
	switch role {
	case "":
		role = model.RoleUser
	case model.RoleUser, model.RoleCourier:
	default:
		fields["role"] = "must be 'user' or 'courier'"
	}

	return registerInput{Name: name, Email: email, Phone: phone, Password: req.Password, Role: role}, fields
}

func checkPassword(pw string) string {
	switch {
	case pw == "":
		return "is required"
	case len(pw) < 8:
		return "must be at least 8 characters"
	case len(pw) > 72: // bcrypt ignores everything after 72 bytes
		return "must be at most 72 bytes"
	}
	var hasLetter, hasDigit bool
	for _, r := range pw {
		hasLetter = hasLetter || unicode.IsLetter(r)
		hasDigit = hasDigit || unicode.IsDigit(r)
	}
	if !hasLetter || !hasDigit {
		return "must contain at least one letter and one number"
	}
	return ""
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type createOrderRequest struct {
	PickupLocation  string `json:"pickup_location"`
	DropoffLocation string `json:"dropoff_location"`
	PackageDetails  string `json:"package_details"`
	DeliveryTime    string `json:"delivery_time"`
}

type createOrderInput struct {
	Pickup, Dropoff, Package string
	DeliveryTime             time.Time
}

func validateCreateOrder(req createOrderRequest, now time.Time) (createOrderInput, map[string]string) {
	fields := map[string]string{}

	text := func(field, value string, max int) string {
		v := strings.TrimSpace(value)
		switch n := utf8.RuneCountInString(v); {
		case n == 0:
			fields[field] = "is required"
		case n < 3 || n > max:
			fields[field] = "must be between 3 and " + strconv.Itoa(max) + " characters"
		}
		return v
	}
	in := createOrderInput{
		Pickup:  text("pickup_location", req.PickupLocation, 255),
		Dropoff: text("dropoff_location", req.DropoffLocation, 255),
		Package: text("package_details", req.PackageDetails, 500),
	}

	raw := strings.TrimSpace(req.DeliveryTime)
	if raw == "" {
		fields["delivery_time"] = "is required"
	} else if t, err := time.Parse(time.RFC3339, raw); err != nil {
		fields["delivery_time"] = "must be an ISO-8601 timestamp with a timezone, e.g. 2026-11-10T14:30:00Z"
	} else if !t.After(now) {
		fields["delivery_time"] = "must be in the future"
	} else {
		in.DeliveryTime = t.UTC().Truncate(time.Second)
	}

	return in, fields
}
