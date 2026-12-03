package wsfn

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
)

// This file holds the status a redirect is sent with, and the CSV file that can
// carry it (wsfn/DR-0017). The destination, the overlap rules and the router
// are in wsfn.go.

// redirectStatuses are the statuses a redirect may be sent with: 301 and 308
// are permanent, 302 and 307 temporary; 307 and 308 keep the method of the
// request, which 301 and 302 may not. 301 is the default.
var redirectStatuses = []int{
	http.StatusMovedPermanently, http.StatusFound,
	http.StatusTemporaryRedirect, http.StatusPermanentRedirect,
}

func validRedirectStatus(status int) bool {
	for _, s := range redirectStatuses {
		if s == status {
			return true
		}
	}
	return false
}

// parseRedirectStatus reads a status from a CSV cell: digits and nothing else,
// one of redirectStatuses. "+307", "307.0", " 3O1" and "303" are not.
func parseRedirectStatus(s string) (int, bool) {
	if s == "" || len(s) > 3 {
		return 0, false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || !validRedirectStatus(n) {
		return 0, false
	}
	return n, true
}

// SetRedirectStatus sets the status the redirect of a path is sent with: 301
// (the default), 302, 307 or 308. The path is the one the redirect was added
// with. A status that is not one of those, or a path with no redirect, is a
// configuration error and changes nothing.
//
// @param target {string} the path of a redirect
// @param status {int} 301, 302, 307 or 308
// @returns {error} nil, or an error of class ExitConfig
// @example
//
//	svc, _ := MakeRedirectService(map[string]string{"/maintenance/": "/back-soon/"})
//	err := svc.SetRedirectStatus("/maintenance/", 307)
func (r *RedirectService) SetRedirectStatus(target string, status int) error {
	if err := r.setStatus(target, status); err != nil {
		return fmt.Errorf("redirects: %w", err)
	}
	return nil
}

func (r *RedirectService) setStatus(target string, status int) error {
	if !validRedirectStatus(status) {
		return ConfigError(fmt.Errorf("%q: the status %d is not one of 301, 302, 307 or 308", target, status))
	}
	if _, ok := r.routes[target]; !ok {
		return ConfigError(fmt.Errorf("%q matches no redirect: a status belongs to the path of a redirect, written as it is there", target))
	}
	if r.status == nil {
		r.status = map[string]int{}
	}
	r.status[target] = status
	return nil
}

// Status returns the status the redirect of a path is sent with: the one set,
// else 301. It is 0 for a path that has no redirect.
//
// @param target {string} the path of a redirect
// @returns {int} the status, or 0 if there is no such redirect
func (r *RedirectService) Status(target string) int {
	if _, ok := r.routes[target]; !ok {
		return 0
	}
	if s, ok := r.status[target]; ok {
		return s
	}
	return http.StatusMovedPermanently
}

// redirectRow is a redirect read from the CSV file, with the line it is on.
type redirectRow struct {
	line       int
	path, dest string
	status     int // 0 when the row gave none
}

// readRedirectRows reads the CSV file of redirects. A row is a path, where it
// goes and, optionally, a status; a cell after those is a note for people and
// other tools, which is never read. Rows may have different numbers of cells.
// A row whose first three cells are empty (or spaces) is an empty row, so a
// spreadsheet can have separator rows, with a note on one if it likes; lines
// that start with # are comments. A bad row is an error of class ExitConfig
// naming the file and the line, counted in lines of the file: a row with one
// cell, with a path or destination that is empty, with a third cell that is not
// a status, or a path that an earlier row has.
func readRedirectRows(fName string) ([]redirectRow, error) {
	src, err := os.ReadFile(fName)
	if err != nil {
		return nil, classifyLoad(err)
	}
	r := csv.NewReader(bytes.NewReader(src))
	// Allow support for comment rows
	r.Comment = '#'
	// We count the cells ourselves so the error can name the line.
	r.FieldsPerRecord = -1
	var (
		rows []redirectRow
		seen = map[string]int{}
	)
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, ConfigError(fmt.Errorf("%s: %w", fName, err))
		}
		line, _ := r.FieldPos(0)
		bad := func(format string, a ...interface{}) error {
			return ConfigError(fmt.Errorf("%s: line %d: %s", fName, line, fmt.Sprintf(format, a...)))
		}
		cell := func(i int) string {
			if i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		if cell(0) == "" && cell(1) == "" && cell(2) == "" {
			continue
		}
		if len(row) < 2 {
			return nil, bad("expected a path and where it goes, got %d cell", len(row))
		}
		if cell(0) == "" {
			return nil, bad("the path is empty")
		}
		if cell(1) == "" {
			return nil, bad("%q has no destination", cell(0))
		}
		status := 0
		if s := cell(2); s != "" {
			var ok bool
			if status, ok = parseRedirectStatus(s); !ok {
				return nil, bad("%q is not a status: write 301, 302, 307 or 308, or leave the cell empty (301)", s)
			}
		}
		// A path or destination without its leading slash gets one.
		path, dest := cell(0), cell(1)
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		if !strings.HasPrefix(dest, "/") {
			dest = "/" + dest
		}
		if first, dup := seen[path]; dup {
			return nil, bad("%s is also on line %d: keep one", path, first)
		}
		seen[path] = line
		rows = append(rows, redirectRow{line: line, path: path, dest: dest, status: status})
	}
	return rows, nil
}

// LoadRedirectsWithStatus reads a CSV file of redirects and returns the
// destinations by path and the statuses the rows gave, by path: a path with no
// status in its row is not in the second map, and is a 301. The columns are the
// path, the destination and an optional status (301, 302, 307 or 308); any
// column after those is ignored.
//
// @param fName {string} the CSV file
// @returns {map[string]string} each path and where it goes
// @returns {map[string]int} each path whose row gave a status, and the status
// @returns {error} an error naming the file and line of a bad row (ExitConfig), or a missing file (ExitNoInput)
// @example
//
//	dests, statuses, err := LoadRedirectsWithStatus("redirects.csv")
func LoadRedirectsWithStatus(fName string) (map[string]string, map[string]int, error) {
	rows, err := readRedirectRows(fName)
	if err != nil {
		return nil, nil, err
	}
	dests, statuses := map[string]string{}, map[string]int{}
	for _, row := range rows {
		dests[row.path] = row.dest
		if row.status != 0 {
			statuses[row.path] = row.status
		}
	}
	return dests, statuses, nil
}

// buildRedirects makes the RedirectService a configuration describes: the
// redirects_csv file, if there is one, and the [redirects] table, which wins
// when both name the same path, with the statuses of the CSV rows and of the
// [redirect_status] table (wsfn/DR-0017). A path's status is the one in
// [redirect_status] if it names the path, else the one in the row that gave the
// destination in use, else 301: a CSV status does not follow a destination
// that the table replaced. It also returns a warning for each path that is in
// both, saying which one is used, for the caller to log. It returns an error
// of class ExitConfig when a redirect cannot work, or when [redirect_status]
// names a path with no redirect or a status that is not allowed, and
// ExitNoInput when the file is not there.
func (w *WebService) buildRedirects() (*RedirectService, []string, error) {
	var (
		dests      = map[string]string{}
		statuses   = map[string]int{}
		csvRows    = map[string]redirectRow{}
		collisions []string
	)
	if w.RedirectsCSV != "" {
		rows, err := readRedirectRows(w.RedirectsCSV)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			dests[row.path] = row.dest
			csvRows[row.path] = row
			if row.status != 0 {
				statuses[row.path] = row.status
			}
		}
	}
	for _, path := range sortedKeys(w.Redirects) {
		if row, ok := csvRows[path]; ok {
			delete(statuses, path)
			status := "301"
			if row.status != 0 {
				status = strconv.Itoa(row.status)
			}
			collisions = append(collisions, fmt.Sprintf("redirects: %s is in both redirects_csv (line %d, %s, %s) and [redirects] (%s); using [redirects]",
				path, row.line, row.dest, status, w.Redirects[path]))
		}
		dests[path] = w.Redirects[path]
	}
	svc, err := MakeRedirectService(dests)
	if err != nil {
		return nil, nil, err
	}
	for _, path := range sortedKeys(statuses) {
		if err := svc.setStatus(path, statuses[path]); err != nil {
			return nil, nil, fmt.Errorf("redirects_csv: %w", err)
		}
	}
	for _, path := range sortedKeys(w.RedirectStatus) {
		if err := svc.setStatus(path, w.RedirectStatus[path]); err != nil {
			return nil, nil, fmt.Errorf("redirect_status: %w", err)
		}
	}
	return svc, collisions, nil
}
