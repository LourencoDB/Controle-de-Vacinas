//go:build linux

package main

/*
#cgo LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>
static int bindtext(sqlite3_stmt *s, int i, const char *v, int n) { return sqlite3_bind_text(s,i,v,n,SQLITE_TRANSIENT); }
*/
import "C"
import (
	"fmt"
	"unsafe"
)

type database struct{ ptr *C.sqlite3 }

func openDB(path string) (*database, error) {
	s := C.CString(path)
	defer C.free(unsafe.Pointer(s))
	d := &database{}
	if C.sqlite3_open(s, &d.ptr) != 0 {
		e := d.err()
		d.close()
		return nil, e
	}
	return d, nil
}
func (d *database) err() error { return fmt.Errorf("SQLite: %s", C.GoString(C.sqlite3_errmsg(d.ptr))) }
func (d *database) close()     { C.sqlite3_close(d.ptr) }
func (d *database) query(sql string, args ...string) ([][]string, error) {
	s := C.CString(sql)
	defer C.free(unsafe.Pointer(s))
	var st *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(d.ptr, s, -1, &st, nil) != 0 {
		return nil, d.err()
	}
	defer C.sqlite3_finalize(st)
	for i, a := range args {
		v := C.CString(a)
		r := C.bindtext(st, C.int(i+1), v, C.int(len(a)))
		C.free(unsafe.Pointer(v))
		if r != 0 {
			return nil, d.err()
		}
	}
	var out [][]string
	n := int(C.sqlite3_column_count(st))
	for {
		r := C.sqlite3_step(st)
		if r == C.SQLITE_DONE {
			return out, nil
		}
		if r != C.SQLITE_ROW {
			return nil, d.err()
		}
		row := make([]string, n)
		for i := range row {
			p := C.sqlite3_column_text(st, C.int(i))
			if p != nil {
				row[i] = C.GoStringN((*C.char)(unsafe.Pointer(p)), C.sqlite3_column_bytes(st, C.int(i)))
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
	name := C.CString("main")
	defer C.free(unsafe.Pointer(name))
	b := C.sqlite3_backup_init(dest.ptr, name, d.ptr, name)
	if b == nil {
		return dest.err()
	}
	r := C.sqlite3_backup_step(b, -1)
	f := C.sqlite3_backup_finish(b)
	if r != C.SQLITE_DONE || f != C.SQLITE_OK {
		return dest.err()
	}
	return nil
}
