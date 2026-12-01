package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed ui.html logo.png icone.ico
var assets embed.FS

const dateLayout = "2006-01-02"
const warningDays = 30

var initial = map[int][]string{2: {"Pentavalente", "Pneumo 20", "Poliomielite (VIP)", "Rotavírus"}, 3: {"Meningo C"}, 4: {"Pentavalente", "Pneumo 10", "Poliomielite (VIP)", "Rotavírus"}, 5: {"Meningo C"}, 6: {"Pentavalente", "Poliomielite (VIP)", "Influenza", "COVID"}, 7: {"Influenza", "COVID"}, 9: {"COVID", "Febre Amarela"}, 12: {"Pneumo 20", "Meningocócica ACWY", "Tríplice viral (VTV)"}, 15: {"Difteria Tétano e Coqueluche (DTP)", "Hepatite A", "Poliomielite (VIP)", "Tríplice viral (VTV)", "Varicela"}}

type Rule struct {
	ID, Months       int
	Name, From, Note string
	Active           bool
}
type Child struct {
	ID                                                             int
	Name, Birth, Guardian, Contact, Note, Age, Status, Label, Next string
	Late, Today, Soon, Done, Total                                 int
	Doses                                                          []Dose
}
type Dose struct {
	Rule
	Due, Status, Label, Kind, Date, Reason string
	Days                                   int
}
type Page struct {
	Base, View, Today, Search, Filter, Flash, Error, Path string
	Children                                              []Child
	Child                                                 Child
	Rules                                                 []Rule
	Rule                                                  Rule
	Counts                                                map[string]int
	Warning                                               int
}
type App struct {
	db               *database
	mu               sync.Mutex
	base, host, path string
	tpl              *template.Template
	server           *http.Server
	life             *tabLifecycle
}

func (a *App) q(s string, args ...string) [][]string {
	r, e := a.db.query(s, args...)
	if e != nil {
		panic(e)
	}
	return r
}
func num(s string) int {
	n, e := strconv.Atoi(s)
	if e != nil {
		return 0
	}
	return n
}
func str(n int) string { return strconv.Itoa(n) }
func today() time.Time {
	n := time.Now()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}
func parseDate(s string) time.Time {
	t, e := time.Parse(dateLayout, s)
	if e != nil {
		panic(fmt.Errorf("Data inválida."))
	}
	return t
}
func addMonths(t time.Time, m int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(m), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	d := t.Day()
	if d > last {
		d = last
	}
	return first.AddDate(0, 0, d-1)
}
func fmtDate(s string) string {
	if s == "" {
		return "—"
	}
	t, e := time.Parse(dateLayout, s)
	if e != nil {
		return s
	}
	return t.Format("02/01/2006")
}
func dateInput(s string) string {
	if s == "" {
		return ""
	}
	return fmtDate(s)
}

// Convert Brazilian form dates to ISO for database compatibility and date comparisons.
func formDate(r *http.Request, k string, required bool) string {
	s := field(r, k, 10, required)
	if s == "" {
		return ""
	}
	t, e := time.Parse("02/01/2006", s)
	if e != nil || t.Format("02/01/2006") != s || t.Year() < 1 {
		panic(fmt.Errorf("Data inválida: informe uma data válida no formato dd/mm/aaaa."))
	}
	return t.Format(dateLayout)
}
func age(b, t time.Time) string {
	m := (t.Year()-b.Year())*12 + int(t.Month()-b.Month())
	if addMonths(b, m).After(t) {
		m--
	}
	d := int(t.Sub(addMonths(b, m)).Hours() / 24)
	return fmt.Sprintf("%d m · %d d", m, d)
}
func (a *App) init() {
	for _, s := range []string{`PRAGMA foreign_keys=ON`, `PRAGMA busy_timeout=5000`, `CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY,value TEXT NOT NULL)`, `CREATE TABLE IF NOT EXISTS children(id INTEGER PRIMARY KEY,name TEXT NOT NULL,birth TEXT NOT NULL,guardian TEXT NOT NULL DEFAULT '',note TEXT NOT NULL DEFAULT '',contact TEXT NOT NULL DEFAULT '')`, `CREATE TABLE IF NOT EXISTS rules(id INTEGER PRIMARY KEY,name TEXT NOT NULL,months INTEGER NOT NULL CHECK(months BETWEEN 0 AND 240),birth_from TEXT NOT NULL DEFAULT '',note TEXT NOT NULL DEFAULT '',active INTEGER NOT NULL DEFAULT 1)`, `CREATE TABLE IF NOT EXISTS records(child_id INTEGER NOT NULL REFERENCES children(id),rule_id INTEGER NOT NULL REFERENCES rules(id),kind TEXT NOT NULL CHECK(kind IN ('applied','exception')),date TEXT NOT NULL,reason TEXT NOT NULL DEFAULT '',snapshot_name TEXT NOT NULL,snapshot_months INTEGER NOT NULL,snapshot_due TEXT NOT NULL,PRIMARY KEY(child_id,rule_id))`} {
		a.q(s)
	}
	a.q("BEGIN IMMEDIATE")
	ok := false
	defer func() {
		if !ok {
			a.db.query("ROLLBACK")
		}
	}()
	// Migrate existing databases without changing existing child or vaccination records.
	hasContact := false
	for _, column := range a.q("PRAGMA table_info(children)") {
		if column[1] == "contact" {
			hasContact = true
			break
		}
	}
	if !hasContact {
		a.q("ALTER TABLE children ADD COLUMN contact TEXT NOT NULL DEFAULT ''")
	}
	if len(a.q("SELECT value FROM meta WHERE key='seeded'")) == 0 {
		for _, m := range []int{2, 3, 4, 5, 6, 7, 9, 12, 15} {
			for _, n := range initial[m] {
				note := ""
				if n == "COVID" || n == "Influenza" || n == "Rotavírus" || strings.HasPrefix(n, "Pneumo") {
					note = "Conferir indicação, intervalo e limites conforme orientação da equipe de saúde."
				}
				a.q("INSERT INTO rules(name,months,note) VALUES(?,?,?)", n, str(m), note)
			}
		}
		a.q("INSERT INTO meta VALUES('seeded','1')")
	}
	a.q("COMMIT")
	ok = true
}
func (a *App) rules() []Rule {
	var out []Rule
	for _, r := range a.q("SELECT id,name,months,birth_from,note,active FROM rules ORDER BY months,id") {
		out = append(out, Rule{num(r[0]), num(r[2]), r[1], r[3], r[4], r[5] == "1"})
	}
	return out
}
func classify(days int) (string, string) {
	switch {
	case days < 0:
		return "late", "Atrasada"
	case days == 0:
		return "today", "Hoje"
	case days <= warningDays:
		return "soon", "Próxima"
	default:
		return "future", "Futura"
	}
}
func (a *App) children() []Child {
	rs := a.rules()
	records := map[string][]string{}
	for _, r := range a.q("SELECT child_id,rule_id,kind,date,reason,snapshot_name,snapshot_months,snapshot_due FROM records") {
		records[r[0]+":"+r[1]] = r
	}
	var out []Child
	t := today()
	for _, r := range a.q("SELECT id,name,birth,guardian,note,contact FROM children ORDER BY name COLLATE NOCASE,id") {
		c := Child{ID: num(r[0]), Name: r[1], Birth: r[2], Guardian: r[3], Note: r[4], Contact: r[5], Status: "ok", Label: "Sem pendência próxima"}
		b := parseDate(c.Birth)
		c.Age = age(b, t)
		for _, rule := range rs {
			rec, has := records[r[0]+":"+str(rule.ID)]
			if !has && (!rule.Active || (rule.From != "" && c.Birth < rule.From)) {
				continue
			}
			due := addMonths(b, rule.Months)
			d := Dose{Rule: rule, Due: due.Format(dateLayout), Days: int(due.Sub(t).Hours() / 24)}
			if has {
				d.Kind = rec[2]
				d.Date = rec[3]
				d.Reason = rec[4]
				d.Name = rec[5]
				d.Months = num(rec[6])
				d.Due = rec[7]
				if d.Kind == "applied" {
					d.Status = "ok"
					d.Label = "Aplicada"
				} else {
					d.Status = "neutral"
					d.Label = "Exceção registrada"
				}
				c.Done++
			} else {
				d.Status, d.Label = classify(d.Days)
				switch d.Status {
				case "late":
					c.Late++
				case "today":
					c.Today++
				case "soon":
					c.Soon++
				}
				if c.Next == "" || d.Due < c.Next {
					c.Next = d.Due
				}
			}
			c.Total++
			c.Doses = append(c.Doses, d)
		}
		sort.SliceStable(c.Doses, func(i, j int) bool { return c.Doses[i].Due < c.Doses[j].Due })
		switch {
		case c.Late > 0:
			c.Status = "late"
			c.Label = "Pendência atrasada"
		case c.Today > 0:
			c.Status = "today"
			c.Label = "Vacina prevista hoje"
		case c.Soon > 0:
			c.Status = "soon"
			c.Label = "Próxima em até 30 dias"
		case c.Total == 0:
			c.Status = "neutral"
			c.Label = "Sem etapas configuradas"
		case c.Done == c.Total:
			c.Label = "Etapas cadastradas resolvidas"
		}
		out = append(out, c)
	}
	return out
}
func (a *App) findChild(id int) Child {
	for _, c := range a.children() {
		if c.ID == id {
			return c
		}
	}
	panic(fmt.Errorf("Criança não encontrada."))
}
func (a *App) findRule(id int) Rule {
	for _, r := range a.rules() {
		if r.ID == id {
			return r
		}
	}
	panic(fmt.Errorf("Etapa não encontrada."))
}
func field(r *http.Request, k string, max int, required bool) string {
	s := strings.TrimSpace(r.FormValue(k))
	if len([]rune(s)) > max || strings.ContainsRune(s, 0) || (required && s == "") {
		panic(fmt.Errorf("Campo inválido: %s.", k))
	}
	return s
}
func idField(r *http.Request, k string) int {
	n := num(r.FormValue(k))
	if n <= 0 {
		panic(fmt.Errorf("Identificador inválido."))
	}
	return n
}
func (a *App) render(w http.ResponseWriter, p Page) {
	p.Base = a.base
	p.Today = today().Format(dateLayout)
	p.Warning = warningDays
	p.Path = a.path
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if e := a.tpl.ExecuteTemplate(w, "page", p); e != nil {
		log.Print(e)
	}
}
func (a *App) redirect(w http.ResponseWriter, r *http.Request, path, msg string) {
	http.Redirect(w, r, a.base+path+"?msg="+msg, http.StatusSeeOther)
}
func (a *App) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "strict-origin")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	if r.Host != a.host || !strings.HasPrefix(r.URL.Path, a.base+"/") {
		http.NotFound(w, r)
		return
	}
	// Long-lived tab connections must not hold the database mutex.
	if r.URL.Path == a.base+"/presence" {
		if a.life == nil || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		a.life.serve(w, r)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	defer func() {
		if e := recover(); e != nil {
			log.Print(e)
			a.render(w, Page{View: "error", Error: fmt.Sprint(e)})
		}
	}()
	path := strings.TrimPrefix(r.URL.Path, a.base)
	p := Page{Flash: r.URL.Query().Get("msg")}
	if r.Method == "POST" {
		if origin := r.Header.Get("Origin"); origin != "http://"+a.host && !(origin == "null" && r.Header.Get("Sec-Fetch-Site") == "same-origin") {
			http.Error(w, "Origem inválida", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 65536)
		if e := r.ParseForm(); e != nil {
			panic(e)
		}
		switch path {
		case "/child/save":
			name := field(r, "name", 180, true)
			birth := formDate(r, "birth", true)
			b := parseDate(birth)
			if b.After(today()) || b.Year() < 1900 {
				panic(fmt.Errorf("Nascimento fora do intervalo permitido."))
			}
			g := field(r, "guardian", 180, false)
			c := field(r, "contact", 180, false)
			n := field(r, "note", 1000, false)
			id := num(r.FormValue("id"))
			if id > 0 {
				a.findChild(id)
				a.q("UPDATE children SET name=?,birth=?,guardian=?,note=?,contact=? WHERE id=?", name, birth, g, n, c, str(id))
			} else {
				a.q("INSERT INTO children(name,birth,guardian,note,contact) VALUES(?,?,?,?,?)", name, birth, g, n, c)
				id = num(a.q("SELECT last_insert_rowid()")[0][0])
			}
			a.redirect(w, r, "/child/"+str(id), "salvo")
		case "/rule/save":
			name := field(r, "name", 180, true)
			m, e := strconv.Atoi(r.FormValue("months"))
			if e != nil || m < 0 || m > 240 {
				panic(fmt.Errorf("Idade deve estar entre 0 e 240 meses."))
			}
			from := formDate(r, "from", false)
			if from != "" {
				parseDate(from)
			}
			note := field(r, "note", 1000, false)
			id := num(r.FormValue("id"))
			if id > 0 {
				a.findRule(id)
				a.q("UPDATE rules SET name=?,months=?,birth_from=?,note=? WHERE id=?", name, str(m), from, note, str(id))
			} else {
				if len(a.q("SELECT id FROM rules WHERE name=? COLLATE NOCASE AND months=? AND birth_from=? AND active=1", name, str(m), from)) > 0 {
					panic(fmt.Errorf("Já existe uma etapa ativa com esse nome, idade e vigência."))
				}
				a.q("INSERT INTO rules(name,months,birth_from,note) VALUES(?,?,?,?)", name, str(m), from, note)
			}
			a.redirect(w, r, "/rules", "salvo")
		case "/rule/toggle":
			id := idField(r, "id")
			a.findRule(id)
			a.q("UPDATE rules SET active=1-active WHERE id=?", str(id))
			a.redirect(w, r, "/rules", "salvo")
		case "/dose/save":
			id := idField(r, "child")
			rid := idField(r, "rule")
			c := a.findChild(id)
			var d Dose
			found := false
			for _, v := range c.Doses {
				if v.ID == rid {
					d = v
					found = true
					break
				}
			}
			if !found {
				panic(fmt.Errorf("Etapa não disponível."))
			}
			kind := r.FormValue("kind")
			if kind != "applied" && kind != "exception" {
				panic(fmt.Errorf("Tipo inválido."))
			}
			date := formDate(r, "date", true)
			dt := parseDate(date)
			if dt.After(today()) || date < c.Birth {
				panic(fmt.Errorf("Data deve estar entre o nascimento e hoje."))
			}
			reason := field(r, "reason", 1000, kind == "exception")
			a.q(`INSERT INTO records(child_id,rule_id,kind,date,reason,snapshot_name,snapshot_months,snapshot_due) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(child_id,rule_id) DO UPDATE SET kind=excluded.kind,date=excluded.date,reason=excluded.reason`, str(id), str(rid), kind, date, reason, d.Name, str(d.Months), d.Due)
			a.redirect(w, r, "/child/"+str(id), "salvo")
		case "/dose/clear":
			id := idField(r, "child")
			rid := idField(r, "rule")
			a.q("DELETE FROM records WHERE child_id=? AND rule_id=?", str(id), str(rid))
			a.redirect(w, r, "/child/"+str(id), "salvo")
		case "/backup":
			// Generate a consistent snapshot in a private temporary directory, then
			// send it as a browser download. Remove the temporary file afterwards.
			dir, e := os.MkdirTemp(filepath.Dir(a.path), "backup-temp-")
			if e != nil {
				panic(e)
			}
			defer os.RemoveAll(dir)
			name := "ControleVacinal_backup_" + time.Now().Format("20060102-150405") + ".db"
			backup := filepath.Join(dir, name)
			if e := a.db.backup(backup); e != nil {
				panic(e)
			}
			f, e := os.Open(backup)
			if e != nil {
				panic(e)
			}
			defer f.Close()
			info, e := f.Stat()
			if e != nil {
				panic(e)
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
			http.ServeContent(w, r, name, info.ModTime(), f)
		case "/exit":
			p.View = "exit"
			a.render(w, p)
			go func() { time.Sleep(300 * time.Millisecond); a.life.stop() }()
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != "GET" {
		http.Error(w, "Método inválido", 405)
		return
	}
	switch {
	case path == "/icone.ico" || path == "/logo.png":
		name := strings.TrimPrefix(path, "/")
		data, err := assets.ReadFile(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if name == "icone.ico" {
			w.Header().Set("Content-Type", "image/x-icon")
		} else {
			w.Header().Set("Content-Type", "image/png")
		}
		w.Write(data)
		return
	case path == "/":
		p.View = "home"
		p.Search = r.URL.Query().Get("q")
		p.Filter = r.URL.Query().Get("status")
		p.Counts = map[string]int{}
		for _, c := range a.children() {
			p.Counts["all"]++
			p.Counts[c.Status]++
			if (p.Filter == "" || p.Filter == "all" || c.Status == p.Filter) && strings.Contains(strings.ToLower(c.Name+" "+c.Guardian), strings.ToLower(p.Search)) {
				p.Children = append(p.Children, c)
			}
		}
		order := map[string]int{"late": 0, "today": 1, "soon": 2, "ok": 3, "neutral": 4}
		sort.SliceStable(p.Children, func(i, j int) bool { return order[p.Children[i].Status] < order[p.Children[j].Status] })
	case path == "/child/new":
		p.View = "childform"
	case strings.HasPrefix(path, "/child/"):
		parts := strings.Split(strings.TrimPrefix(path, "/child/"), "/")
		p.Child = a.findChild(num(parts[0]))
		p.View = "child"
		if len(parts) == 2 && parts[1] == "edit" {
			p.View = "childform"
		}
	case path == "/rules":
		p.View = "rules"
		p.Rules = a.rules()
	case path == "/rule/new":
		p.View = "ruleform"
		p.Rule.Active = true
	case strings.HasPrefix(path, "/rule/"):
		p.View = "ruleform"
		p.Rule = a.findRule(num(strings.TrimPrefix(path, "/rule/")))
	case path == "/settings":
		p.View = "settings"
	default:
		http.NotFound(w, r)
		return
	}
	a.render(w, p)
}
func run() error {
	dir, e := os.UserConfigDir()
	if e != nil {
		return e
	}
	if v := os.Getenv("VACINAS_DATA_DIR"); v != "" {
		dir = v
	} else {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			dir = local
		}
		dir = filepath.Join(dir, "ControleVacinal")
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	path := filepath.Join(dir, "vacinas.db")
	db, e := openDB(path)
	if e != nil {
		return e
	}
	defer db.close()
	var b [24]byte
	if _, e = rand.Read(b[:]); e != nil {
		return e
	}
	a := &App{db: db, base: "/" + hex.EncodeToString(b[:]), path: path}
	defer func() {
		if v := recover(); v != nil {
			notify(fmt.Sprint(v))
		}
	}()
	a.init()
	a.tpl, e = template.New("ui").Funcs(template.FuncMap{"date": fmtDate, "dateInput": dateInput}).ParseFS(assets, "ui.html")
	if e != nil {
		return e
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	a.host = l.Addr().String()
	a.life = newTabLifecycle(90*time.Second, 10*time.Second)
	a.server = &http.Server{Handler: http.HandlerFunc(a.serve), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second}
	url := "http://" + a.host + a.base + "/"
	fmt.Println(url)
	if os.Getenv("VACINAS_NO_BROWSER") == "" {
		if e = browser(url); e != nil {
			notify("Abra este endereço no navegador: " + url)
		}
	}
	// Shutdown waits for ordinary in-flight requests before closing SQLite.
	shutdownDone := make(chan struct{})
	go func() {
		<-a.life.done
		_ = a.server.Shutdown(context.Background())
		close(shutdownDone)
	}()
	e = a.server.Serve(l)
	a.life.stop()
	<-shutdownDone
	if e == http.ErrServerClosed {
		return nil
	}
	return e
}
func main() {
	if e := run(); e != nil {
		notify(e.Error())
	}
}
