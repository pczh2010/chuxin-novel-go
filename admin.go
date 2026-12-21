package main

import "net/http"

func adminUser(r *http.Request) string { return cookieVal(r, "cx_admin") }
func requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if adminUser(r) == "" {
		http.Redirect(w, r, "/admin/index/login.html", 302)
		return false
	}
	return true
}
