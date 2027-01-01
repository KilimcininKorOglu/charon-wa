package mcpserver

import (
	"net/http"
	"slices"
)

var (
	userID   = integer("id", "ID of the user, from list_users").must()
	userRole = choice("role", "admin has full access, user works with assigned accounts, viewer only reads", "admin", "user", "viewer")
)

var adminTools = slices.Concat(sharedTools, []tool{
	{name: "get_statistics", title: "Get statistics", effect: reads, method: http.MethodGet, path: "/api/admin/stats",
		description: "Returns the numbers of the dashboard for the whole installation."},
	{name: "list_users", title: "List users", effect: reads, method: http.MethodGet, path: "/api/admin/users?limit=50",
		description: "Lists the users of Charon, at most 100 on a page.",
		fields:      []field{text("search", "Part of the username, email or full name"), userRole, page, limit}},
	{name: "get_user", title: "Get user", effect: reads, method: http.MethodGet, path: "/api/admin/users/{id}",
		description: "Returns one user.", fields: []field{userID}},
	{name: "create_user", title: "Create user", effect: adds, method: http.MethodPost, path: "/api/admin/users",
		description: "Creates a user with a password. The new user has no WhatsApp accounts until assign_instance.",
		fields: []field{text("username", "Username, at most 50 characters").must(), text("email", "Email address").must(),
			text("password", "Password, 6 characters to 72 bytes").must(), text("full_name", "Full name"), userRole}},
	{name: "update_user", title: "Update user", effect: destroys, method: http.MethodPatch, path: "/api/admin/users/{id}",
		description: "Changes the given fields of a user. A new role and a deactivation end all sessions of the user.",
		fields:      []field{userID, userRole, flag("is_active", "false locks the user out"), text("full_name", "Full name")}},
	{name: "delete_user", title: "Delete user", effect: destroys, method: http.MethodDelete, path: "/api/admin/users/{id}",
		description: "Deletes a user. The warming scripts and templates of the user go to the owner of the API key.", fields: []field{userID}},
	{name: "list_user_instances", title: "List accounts of a user", effect: reads, method: http.MethodGet, path: "/api/admin/users/{id}/instances",
		description: "Lists the WhatsApp accounts that a user may use.", fields: []field{userID}},
	{name: "assign_instance", title: "Assign account to user", effect: adds, method: http.MethodPost, path: "/api/admin/users/{id}/instances",
		description: "Lets a user use a WhatsApp account.", fields: []field{userID, instanceID}},
	{name: "revoke_instance", title: "Revoke account from user", effect: destroys, method: http.MethodDelete, path: "/api/admin/users/{id}/instances/{instanceId}",
		description: "Ends the access of a user to a WhatsApp account. Warming rooms of the user that need it are paused.", fields: []field{userID, instanceID}},
	{name: "list_files", title: "List uploaded files", effect: reads, method: http.MethodGet, path: "/api/files",
		description: "Lists one directory of the uploaded files.", fields: []field{text("path", "Directory. Without it the top one")}},
	{name: "delete_file", title: "Delete uploaded file", effect: destroys, method: http.MethodDelete, path: "/api/files",
		description: "Deletes an uploaded file or an empty directory.", fields: []field{text("path", "Path from list_files").must()}},
	{name: "update_company_details", title: "Update company details", effect: adds, method: http.MethodPost, path: "/api/system/identity", form: true,
		description: "Changes the given company details. An empty text clears a field. Only the web UI can change the logos.",
		fields: []field{text("company_name", "Name"), text("company_short_name", "Short name"), text("company_description", "Description"),
			text("company_address", "Address"), text("company_phone", "Phone number"), text("company_email", "Email address"), text("company_website", "Website")}},
	{name: "set_phone_region", title: "Set default phone region", effect: adds, method: http.MethodPost, path: "/api/system/phone-config",
		description: "Sets the country that is assumed for phone numbers without a country code, for all users.",
		fields:      []field{text("default_region", "Country code such as TR. An empty text demands a country code on every number").must()}},
	{name: "get_sso_settings", title: "Get SSO settings", effect: reads, method: http.MethodGet, path: "/api/system/sso",
		description: "Returns the settings of the single sign-on without the client secret. Only the web UI can change them."},
})
