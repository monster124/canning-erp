package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

func main() {
	path := flag.String("path", "./migrations/super_admin", "migrations dir")
	dsn := flag.String("dsn", os.Getenv("SUPER_ADMIN_DSN"), "postgres DSN")
	flag.Parse()

	if *dsn == "" {
		log.Fatal("DSN is required (--dsn or SUPER_ADMIN_DSN)")
	}

	m, err := migrate.New("file://"+*path, *dsn)
	if err != nil {
		log.Fatalf("migrate init: %v", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		log.Fatalf("migrate up: %v", err)
	}
	ver, dirty, _ := m.Version()
	fmt.Printf("migrated path=%s version=%d dirty=%v\n", *path, ver, dirty)
}
