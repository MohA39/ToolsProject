package mysqlstore

import (
	"errors"
	"fmt"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestIsAccessDenied(t *testing.T) {
	denied := &mysql.MySQLError{Number: 1045, Message: "Access denied for user 'root'@'localhost'"}
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"access denied", denied, true},
		{"wrapped access denied", fmt.Errorf("ping: %w", denied), true},
		{"duplicate entry", &mysql.MySQLError{Number: 1062}, false},
		{"plain error", errors.New("connection refused"), false},
		{"nil", nil, false},
	}
	for _, tc := range tests {
		if got := isAccessDenied(tc.err); got != tc.want {
			t.Errorf("%s: isAccessDenied = %v, want %v", tc.name, got, tc.want)
		}
	}
}
