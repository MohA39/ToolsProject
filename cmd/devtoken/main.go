// Local testing helper. This is not an HTTP login endpoint.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"package-tracker/internal/auth"
)

func main() {
	id := flag.Int64("user", 0, "ID of an existing user")
	role := flag.String("role", "", "that user's role: user, courier or admin")
	flag.Parse()
	secret := os.Getenv("JWT_SECRET")
	if *id <= 0 || !auth.ValidRole(*role) || len(secret) < 32 {
		log.Fatal("provide -user, -role (user, courier or admin) and a JWT_SECRET of at least 32 characters")
	}
	issuer := os.Getenv("JWT_ISSUER")
	if issuer == "" {
		issuer = "package-tracker"
	}
	token, err := auth.NewToken(*id, *role, secret, issuer, time.Hour)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(token)
}
