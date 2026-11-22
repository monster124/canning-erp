package tenant

import "errors"

var (
	ErrInvalidCode           = errors.New("invalid tenant code")
	ErrInvalidSubdomain      = errors.New("invalid tenant subdomain")
	ErrWeakPassword          = errors.New("password does not meet policy")
	ErrUnsupportedLocale     = errors.New("unsupported locale")
	ErrNotFound              = errors.New("tenant not found")
	ErrSuperAdminNotFound    = errors.New("super admin not found")
	ErrSuperAdminInvalidCreds = errors.New("invalid super admin credentials")
	ErrSuperAdminRefreshInvalid = errors.New("invalid super admin refresh token")
	ErrSuperAdminLocked      = errors.New("super admin account locked")
	ErrSuperAdminDisabled    = errors.New("super admin account disabled")
)
