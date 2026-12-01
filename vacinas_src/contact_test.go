package main

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestContactMigrationAndForms(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vacinas.db")
	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.close()
	a := &App{db: db, base: "/test", host: "localhost", path: path}
	// Reproduce the children table of v1.3 before running startup migration.
	a.q(`CREATE TABLE children(id INTEGER PRIMARY KEY,name TEXT NOT NULL,birth TEXT NOT NULL,guardian TEXT NOT NULL DEFAULT '',note TEXT NOT NULL DEFAULT '')`)
	a.q(`INSERT INTO children(id,name,birth,guardian,note) VALUES(1,'Criança teste','2025-01-01','Responsável teste','Observação teste')`)
	a.init()
	a.q(`INSERT INTO records(child_id,rule_id,kind,date,reason,snapshot_name,snapshot_months,snapshot_due) VALUES(1,1,'applied','2025-03-01','','Pentavalente',2,'2025-03-01')`)
	a.init()
	if c := a.findChild(1); c.Contact != "" || c.Guardian != "Responsável teste" || c.Note != "Observação teste" || c.Done != 1 || c.Total != 26 {
		t.Fatalf("migração incorreta: %+v", c)
	}
	a.tpl, err = template.New("ui").Funcs(template.FuncMap{"date": fmtDate, "dateInput": dateInput}).ParseFS(assets, "ui.html")
	if err != nil {
		t.Fatal(err)
	}
	post := func(id, contact string) {
		t.Helper()
		form := url.Values{"id": {id}, "name": {"Criança teste"}, "birth": {"01/01/2025"}, "guardian": {"Responsável teste"}, "note": {"Observação teste"}, "contact": {contact}}
		req := httptest.NewRequest(http.MethodPost, "http://localhost/test/child/save", strings.NewReader(form.Encode()))
		req.Header.Set("Origin", "http://localhost")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.serve(w, req)
		if w.Code != 303 {
			t.Fatalf("save: %d %s", w.Code, w.Body.String())
		}
	}
	get := func(path, expected string) {
		t.Helper()
		w := httptest.NewRecorder()
		a.serve(w, httptest.NewRequest(http.MethodGet, "http://localhost/test"+path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), expected) {
			t.Fatalf("GET %s: conteúdo esperado ausente: %s", path, expected)
		}
	}
	get("/child/new", `name="contact"`)
	post("1", "(46) 99999-9999")
	get("/child/1", "(46) 99999-9999")
	get("/child/1/edit", `value="(46) 99999-9999"`)
	post("0", "(46) 3333-4444")
	get("/child/2", "(46) 3333-4444")
	post("1", "")
	a.init()
	if c := a.findChild(1); c.Contact != "" || c.Done != 1 {
		t.Fatal("limpeza ou histórico incorretos")
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := db.backup(backup); err != nil {
		t.Fatal(err)
	}
	b, err := openDB(backup)
	if err != nil {
		t.Fatal(err)
	}
	defer b.close()
	r, err := b.query("SELECT contact FROM children WHERE id=2")
	if err != nil || len(r) != 1 || r[0][0] != "(46) 3333-4444" {
		t.Fatal("contato ausente no backup", err)
	}
}
