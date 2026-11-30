//go:build windows

package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var sqlite = syscall.NewLazyDLL("winsqlite3.dll")
var pOpen = sqlite.NewProc("sqlite3_open")
var pClose = sqlite.NewProc("sqlite3_close")
var pPrepare = sqlite.NewProc("sqlite3_prepare_v2")
var pStep = sqlite.NewProc("sqlite3_step")
var pFinalize = sqlite.NewProc("sqlite3_finalize")
var pBind = sqlite.NewProc("sqlite3_bind_text")
var pCount = sqlite.NewProc("sqlite3_column_count")
var pText = sqlite.NewProc("sqlite3_column_text")
var pBytes = sqlite.NewProc("sqlite3_column_bytes")
var pErr = sqlite.NewProc("sqlite3_errmsg")

type database struct{ ptr uintptr }

func cstr(p uintptr) string {
	if p == 0 {
		return ""
	}
	b := make([]byte, 0, 128)
	for i := uintptr(0); i < 65536; i++ {
		c := *(*byte)(unsafe.Pointer(p + i))
		if c == 0 {
			break
		}
		b = append(b, c)
	}
	return string(b)
}
func openDB(path string) (*database, error) {
	if e := sqlite.Load(); e != nil {
		return nil, fmt.Errorf("SQLite do Windows indisponível: %w", e)
	}
	s, e := syscall.BytePtrFromString(path)
	if e != nil {
		return nil, e
	}
	d := &database{}
	r, _, _ := pOpen.Call(uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(&d.ptr)))
	runtime.KeepAlive(s)
	if r != 0 {
		e := d.err()
		d.close()
		return nil, e
	}
	return d, nil
}
func (d *database) err() error { p, _, _ := pErr.Call(d.ptr); return fmt.Errorf("SQLite: %s", cstr(p)) }
func (d *database) close() {
	if d.ptr != 0 {
		pClose.Call(d.ptr)
	}
}
func (d *database) query(sql string, args ...string) ([][]string, error) {
	s, e := syscall.BytePtrFromString(sql)
	if e != nil {
		return nil, e
	}
	var st uintptr
	r, _, _ := pPrepare.Call(d.ptr, uintptr(unsafe.Pointer(s)), ^uintptr(0), uintptr(unsafe.Pointer(&st)), 0)
	runtime.KeepAlive(s)
	if r != 0 {
		return nil, d.err()
	}
	if st == 0 {
		return nil, fmt.Errorf("SQL vazio")
	}
	defer pFinalize.Call(st)
	for i, a := range args {
		b, e := syscall.BytePtrFromString(a)
		if e != nil {
			return nil, e
		}
		r, _, _ = pBind.Call(st, uintptr(i+1), uintptr(unsafe.Pointer(b)), uintptr(len(a)), ^uintptr(0))
		runtime.KeepAlive(b)
		if r != 0 {
			return nil, d.err()
		}
	}
	var out [][]string
	n, _, _ := pCount.Call(st)
	for {
		r, _, _ = pStep.Call(st)
		if r == 101 {
			return out, nil
		}
		if r != 100 {
			return nil, d.err()
		}
		row := make([]string, int(n))
		for i := range row {
			p, _, _ := pText.Call(st, uintptr(i))
			l, _, _ := pBytes.Call(st, uintptr(i))
			if p != 0 && l > 0 {
				row[i] = string(unsafe.Slice((*byte)(unsafe.Pointer(p)), int(l)))
			}
		}
		out = append(out, row)
	}
}

func (d *database) backup(path string) error {
	dest, e := openDB(path)
	if e != nil {
		return e
	}
	defer dest.close()
	name := []byte{'m', 'a', 'i', 'n', 0}
	init := sqlite.NewProc("sqlite3_backup_init")
	step := sqlite.NewProc("sqlite3_backup_step")
	finish := sqlite.NewProc("sqlite3_backup_finish")
	b, _, _ := init.Call(dest.ptr, uintptr(unsafe.Pointer(&name[0])), d.ptr, uintptr(unsafe.Pointer(&name[0])))
	runtime.KeepAlive(name)
	if b == 0 {
		return dest.err()
	}
	r, _, _ := step.Call(b, ^uintptr(0))
	f, _, _ := finish.Call(b)
	if r != 101 || f != 0 {
		return dest.err()
	}
	return nil
}
