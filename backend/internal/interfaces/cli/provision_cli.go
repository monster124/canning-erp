package cli

import (
	"context"
	"flag"
	"fmt"
	"os"

	tenantapp "canning-erp/internal/application/tenant"
)

func RunProvisionCLI(uc *tenantapp.ProvisionUseCase) {
	fs := flag.NewFlagSet("tenant-provision", flag.ExitOnError)
	name := fs.String("name", "", "tenant display name")
	slug := fs.String("slug", "", "tenant slug (db suffix)")
	email := fs.String("admin-email", "", "first admin email")
	pass := fs.String("admin-password", "", "first admin password")
	locale := fs.String("locale", "ru", "locale")
	_ = fs.Parse(os.Args[1:])

	t, err := uc.Execute(context.Background(), tenantapp.ProvisionInput{
		Name: *name, Slug: *slug, AdminEmail: *email, AdminPass: *pass, Locale: *locale,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "provision failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("tenant %s created (db=%s)\n", t.Slug, t.DBName)
}
