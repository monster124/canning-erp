package tenant

type ProvisionRequest struct {
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	AdminEmail string `json:"admin_email"`
	AdminPass  string `json:"admin_password"`
	Locale     string `json:"locale"`
}

type ProvisionResponse struct {
	ID     string `json:"id"`
	Slug   string `json:"slug"`
	DBName string `json:"db_name"`
	Status string `json:"status"`
}

type ProvisionInput struct {
	Name       string
	Slug       string
	AdminEmail string
	AdminPass  string
	Locale     string
}

type SuspendRequest struct {
	Reason string `json:"reason"`
}

type SuperAdminLoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type SuperAdminLoginResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}
