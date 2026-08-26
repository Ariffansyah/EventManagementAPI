package rbac

type Role string

const (
	RoleAdmin   Role = "ADMIN"
	RolePanitia Role = "PANITIA"
	RoleUser    Role = "USER"
)
