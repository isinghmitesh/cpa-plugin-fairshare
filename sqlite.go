package main

// Minimal SQLite access for reading EasyCLIProxyAPI's price table. It loads
// the SQLite library that ships with the operating system when first needed,
// so the plugin links nothing new and still loads where SQLite is missing:
//   - macOS: /usr/lib/libsqlite3.dylib
//   - Linux: libsqlite3.so.0
//   - Windows 10 and later: winsqlite3.dll from System32

/*
#cgo linux LDFLAGS: -ldl
#include <stdlib.h>
#ifdef _WIN32
#include <windows.h>
#ifndef LOAD_LIBRARY_SEARCH_SYSTEM32
#define LOAD_LIBRARY_SEARCH_SYSTEM32 0x00000800
#endif
#else
#include <dlfcn.h>
#endif

typedef struct fs_db fs_db;
typedef struct fs_stmt fs_stmt;

typedef int (*fs_open_fn)(const char*, fs_db**, int, const char*);
typedef int (*fs_busy_fn)(fs_db*, int);
typedef int (*fs_prepare_fn)(fs_db*, const char*, int, fs_stmt**, const char**);
typedef int (*fs_stmt_fn)(fs_stmt*);
typedef const unsigned char* (*fs_text_fn)(fs_stmt*, int);
typedef double (*fs_double_fn)(fs_stmt*, int);
typedef int (*fs_close_fn)(fs_db*);
typedef const char* (*fs_errmsg_fn)(fs_db*);
typedef int (*fs_exec_fn)(fs_db*, const char*, void*, void*, char**);

static fs_open_fn p_open;
static fs_busy_fn p_busy;
static fs_prepare_fn p_prepare;
static fs_stmt_fn p_step, p_finalize;
static fs_text_fn p_text;
static fs_double_fn p_double;
static fs_close_fn p_close;
static fs_errmsg_fn p_errmsg;
static fs_exec_fn p_exec;

static void* fs_sym(void* lib, const char* name) {
#ifdef _WIN32
	return (void*)GetProcAddress((HMODULE)lib, name);
#else
	return dlsym(lib, name);
#endif
}

static int fs_load(void) {
	void* lib = NULL;
#ifdef _WIN32
	lib = (void*)LoadLibraryExA("winsqlite3.dll", NULL, LOAD_LIBRARY_SEARCH_SYSTEM32);
#elif defined(__APPLE__)
	lib = dlopen("/usr/lib/libsqlite3.dylib", RTLD_NOW | RTLD_LOCAL);
#else
	lib = dlopen("libsqlite3.so.0", RTLD_NOW | RTLD_LOCAL);
	if (!lib) lib = dlopen("libsqlite3.so", RTLD_NOW | RTLD_LOCAL);
#endif
	if (!lib) return 0;
	p_open = (fs_open_fn)fs_sym(lib, "sqlite3_open_v2");
	p_busy = (fs_busy_fn)fs_sym(lib, "sqlite3_busy_timeout");
	p_prepare = (fs_prepare_fn)fs_sym(lib, "sqlite3_prepare_v2");
	p_step = (fs_stmt_fn)fs_sym(lib, "sqlite3_step");
	p_finalize = (fs_stmt_fn)fs_sym(lib, "sqlite3_finalize");
	p_text = (fs_text_fn)fs_sym(lib, "sqlite3_column_text");
	p_double = (fs_double_fn)fs_sym(lib, "sqlite3_column_double");
	p_close = (fs_close_fn)fs_sym(lib, "sqlite3_close_v2");
	p_errmsg = (fs_errmsg_fn)fs_sym(lib, "sqlite3_errmsg");
	p_exec = (fs_exec_fn)fs_sym(lib, "sqlite3_exec");
	return p_open && p_busy && p_prepare && p_step && p_finalize && p_text &&
		p_double && p_close && p_errmsg && p_exec;
}

static int fs_open(const char* path, int flags, fs_db** db) { return p_open(path, db, flags, NULL); }
static int fs_busy(fs_db* db, int ms) { return p_busy(db, ms); }
static int fs_prepare(fs_db* db, const char* sql, fs_stmt** st) { return p_prepare(db, sql, -1, st, NULL); }
static int fs_step(fs_stmt* st) { return p_step(st); }
static int fs_finalize(fs_stmt* st) { return p_finalize(st); }
static const char* fs_text(fs_stmt* st, int i) { return (const char*)p_text(st, i); }
static double fs_double(fs_stmt* st, int i) { return p_double(st, i); }
static int fs_close(fs_db* db) { return p_close(db); }
static const char* fs_errmsg(fs_db* db) { return p_errmsg(db); }
static int fs_exec(fs_db* db, const char* sql) { return p_exec(db, sql, NULL, NULL, NULL); }
*/
import "C"

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"
)

const (
	sqliteOK        = 0
	sqliteRow       = 100
	sqliteDone      = 101
	sqliteReadOnly  = 0x1
	sqliteReadWrite = 0x2
	sqliteCreate    = 0x4
)

var (
	sqliteOnce      sync.Once
	sqliteAvailable bool
)

var errNoSQLite = errors.New("this system has no SQLite library to read the app's price table")

type sqliteDB struct{ p *C.fs_db }

// sqliteOpen opens path. Read-only connections never change the file.
func sqliteOpen(path string, write bool) (*sqliteDB, error) {
	sqliteOnce.Do(func() { sqliteAvailable = C.fs_load() == 1 })
	if !sqliteAvailable {
		return nil, errNoSQLite
	}
	flags := C.int(sqliteReadOnly)
	if write {
		flags = sqliteReadWrite | sqliteCreate
	}
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var db *C.fs_db
	rc := C.fs_open(cpath, flags, &db)
	d := &sqliteDB{db}
	if rc != sqliteOK {
		err := d.err("open", rc)
		d.close()
		return nil, err
	}
	C.fs_busy(db, 2000)
	return d, nil
}

func (d *sqliteDB) err(what string, rc C.int) error {
	if d.p == nil {
		return fmt.Errorf("sqlite %s: code %d", what, int(rc))
	}
	return fmt.Errorf("sqlite %s: %s", what, C.GoString(C.fs_errmsg(d.p)))
}

func (d *sqliteDB) close() {
	if d.p != nil {
		C.fs_close(d.p)
		d.p = nil
	}
}

// exec runs statements that return no rows. Only tests write.
func (d *sqliteDB) exec(sql string) error {
	csql := C.CString(sql)
	defer C.free(unsafe.Pointer(csql))
	if rc := C.fs_exec(d.p, csql); rc != sqliteOK {
		return d.err("exec", rc)
	}
	return nil
}

type sqliteRows struct{ s *C.fs_stmt }

func (r sqliteRows) text(i int) string { return C.GoString(C.fs_text(r.s, C.int(i))) }
func (r sqliteRows) float(i int) float64 {
	return float64(C.fs_double(r.s, C.int(i)))
}

// query calls row once for each result row.
func (d *sqliteDB) query(sql string, row func(sqliteRows)) error {
	csql := C.CString(sql)
	defer C.free(unsafe.Pointer(csql))
	var s *C.fs_stmt
	if rc := C.fs_prepare(d.p, csql, &s); rc != sqliteOK {
		return d.err("prepare", rc)
	}
	defer C.fs_finalize(s)
	for {
		switch rc := C.fs_step(s); rc {
		case sqliteRow:
			row(sqliteRows{s})
		case sqliteDone:
			return nil
		default:
			return d.err("step", rc)
		}
	}
}
