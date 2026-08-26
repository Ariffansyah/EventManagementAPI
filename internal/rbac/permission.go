package rbac

type Permission string

const (
	PermissionManageUsers    Permission = "users:manage"
	PermissionManageEvents   Permission = "events:manage"
	PermissionViewEvents     Permission = "events:view"
	PermissionManageTickets  Permission = "tickets:manage"
	PermissionCheckInTickets Permission = "tickets:checkin"
	PermissionViewOwnTickets Permission = "tickets:view_own"
)

var rolePermissions = map[Role][]Permission{
	RoleAdmin: {
		PermissionManageUsers,
		PermissionManageEvents,
		PermissionViewEvents,
		PermissionManageTickets,
		PermissionCheckInTickets,
		PermissionViewOwnTickets,
	},
	RolePanitia: {
		PermissionManageEvents,
		PermissionViewEvents,
		PermissionCheckInTickets,
		PermissionViewOwnTickets,
	},
	RoleUser: {
		PermissionViewEvents,
		PermissionViewOwnTickets,
	},
}

func HasPermission(role Role, permission Permission) bool {
	for _, p := range rolePermissions[role] {
		if p == permission {
			return true
		}
	}
	return false
}
