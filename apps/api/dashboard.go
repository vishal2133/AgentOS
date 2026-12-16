package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"strconv"
)

//go:embed dashboard.sql
var dashboardSQL string

func (a *authAPI) dashboard(w http.ResponseWriter, r *http.Request, p principal) {
	var offset uint64
	var err error
	if r.URL.Query().Has("offset") {
		offset, err = strconv.ParseUint(r.URL.Query().Get("offset"), 10, 31)
		if err != nil {
			reject(w, 400)
			return
		}
	}
	var data json.RawMessage
	if err = a.store.QueryRow(r.Context(), dashboardSQL, p.owner, int32(offset), demoInstance() != "", a.desktop != nil).Scan(&data); err != nil {
		reject(w, 503)
		return
	}
	respond(w, 200, data)
}
