package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The identity service owns the users table. When this service needs to know
// something about a user (a courier's name and phone, whether a courier is
// active) it asks the identity service over HTTP.

type Person struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Phone  string `json:"phone"`
	Role   string `json:"role"`
	Active bool   `json:"is_active"`
}

var ErrUnknownUser = errors.New("user not found")

// becomes a 503 in writeError
var errIdentityUnavailable = errors.New("identity service unavailable")

type UserDirectory interface {
	User(ctx context.Context, id int64) (Person, error) // ErrUnknownUser if there is no such user
	ActiveCouriers(ctx context.Context) ([]Person, error)
}

type IdentityClient struct {
	BaseURL string // e.g. http://identity:8081
	Key     string // same INTERNAL_API_KEY as the identity service
	HTTP    *http.Client
}

func NewIdentityClient(baseURL, key string) *IdentityClient {
	return &IdentityClient{BaseURL: strings.TrimRight(baseURL, "/"), Key: key, HTTP: &http.Client{Timeout: 5 * time.Second}}
}

func (c *IdentityClient) User(ctx context.Context, id int64) (Person, error) {
	var body struct {
		User Person `json:"user"`
	}
	found, err := c.get(ctx, "/internal/users/"+strconv.FormatInt(id, 10), &body)
	if err != nil {
		return Person{}, err
	}
	if !found {
		return Person{}, ErrUnknownUser
	}
	return body.User, nil
}

func (c *IdentityClient) ActiveCouriers(ctx context.Context) ([]Person, error) {
	var body struct {
		Couriers []Person `json:"couriers"`
	}
	found, err := c.get(ctx, "/internal/couriers", &body)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("%w: /internal/couriers not found", errIdentityUnavailable)
	}
	return body.Couriers, nil
}

// found is false for a 404; anything else that isn't a 200 counts as unavailable
func (c *IdentityClient) get(ctx context.Context, path string, out any) (found bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("X-Internal-Key", c.Key)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return false, fmt.Errorf("%w: %v", errIdentityUnavailable, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("%w: %s returned %d", errIdentityUnavailable, path, res.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out); err != nil {
		return false, fmt.Errorf("%w: bad response from %s: %v", errIdentityUnavailable, path, err)
	}
	return true, nil
}
