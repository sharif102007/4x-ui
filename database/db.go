package database

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/mattn/go-sqlite3"
	"io"
	"io/fs"
	"log"
	"os"
	"path"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sharif102007/4x-ui/v2/config"
	"github.com/sharif102007/4x-ui/v2/database/model"
	"github.com/sharif102007/4x-ui/v2/xray"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// RestoreGate keeps HTTP and scheduled operations out of the database file swap.
var RestoreGate sync.RWMutex
var current atomic.Pointer[gorm.DB]

// Generation prevents old caches and pending samples from crossing a restore.
var Generation atomic.Uint64
var ConfigRevision atomic.Uint64

func invalidateClients(tx *gorm.DB) {
	if tx.Statement.Table == "inbounds" && tx.RowsAffected > 0 {
		if m, ok := tx.Statement.Dest.(map[string]interface{}); ok {
			_, a := m["enable"]
			_, b := m["settings"]
			if !a && !b {
				return
			}
		}
		ConfigRevision.Add(1)
	}
}
func init() {
	sql.Register("fourxui", &sqlite3.SQLiteDriver{ConnectHook: func(c *sqlite3.SQLiteConn) error {
		_, err := c.Exec("PRAGMA cache_size=-8192; PRAGMA temp_store=FILE; PRAGMA foreign_keys=ON;", nil)
		return err
	}})
}

const (
	defaultUsername = "admin"
	defaultPassword = "admin"
	defaultSecret   = ""
)

func initModels(db *gorm.DB) error {
	models := []interface{}{
		&model.User{},
		&model.Inbound{},
		&model.OutboundTraffics{},
		&model.Setting{},
		&model.InboundClientIps{},
		&xray.ClientTraffic{},
		&model.SshInbound{},
		&model.SshUser{},
	}
	for _, model := range models {
		if err := db.AutoMigrate(model); err != nil {
			log.Printf("Error auto migrating model: %v", err)
			return err
		}
	}
	return nil
}

func initUser(db *gorm.DB) error {
	empty, err := isTableEmpty(db, "users")
	if err != nil {
		log.Printf("Error checking if users table is empty: %v", err)
		return err
	}
	if empty {
		user := &model.User{
			Username:    defaultUsername,
			Password:    defaultPassword,
			LoginSecret: defaultSecret,
		}
		return db.Create(user).Error
	}
	return nil
}

func isTableEmpty(db *gorm.DB, tableName string) (bool, error) {
	var count int64
	err := db.Table(tableName).Count(&count).Error
	return count == 0, err
}

func InitDB(dbPath string) error {
	dir := path.Dir(dbPath)
	err := os.MkdirAll(dir, fs.ModePerm)
	if err != nil {
		return err
	}

	var gormLogger logger.Interface

	if config.IsDebug() {
		gormLogger = logger.Default
	} else {
		gormLogger = logger.Discard
	}

	c := &gorm.Config{
		Logger:                 gormLogger,
		SkipDefaultTransaction: true,
	}

	// 4x-ui low-RAM profile: WAL + bounded busy wait, without GORM's global
	// prepared-statement cache or SQLite's old 64 MiB page cache.
	dsn := dbPath + "?_busy_timeout=10000&_journal_mode=WAL&_synchronous=NORMAL&_txlock=immediate"
	db, err := gorm.Open(sqlite.New(sqlite.Config{DriverName: "fourxui", DSN: dsn}), c)
	if err != nil {
		return err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return err
	}

	// Keep the connection pool deliberately small on VPSes. SQLite has one
	// writer anyway; extra connections mostly add memory and lock contention.
	sqlDB.SetMaxOpenConns(4)
	sqlDB.SetMaxIdleConns(2)
	ready := false
	defer func() {
		if !ready {
			sqlDB.Close()
		}
	}()
	if err := initModels(db); err != nil {
		return err
	}
	if err := initUser(db); err != nil {
		return err
	}
	db.Callback().Create().After("gorm:create").Register("panel:clients", invalidateClients)
	db.Callback().Update().After("gorm:update").Register("panel:clients", invalidateClients)
	db.Callback().Delete().After("gorm:delete").Register("panel:clients", invalidateClients)
	ConfigRevision.Add(1)
	ready = true
	current.Store(db)
	Generation.Add(1)

	return nil
}

func CloseDB() error {
	db := GetDB()
	if db != nil {

		if err := Checkpoint(); err != nil {
			log.Printf("error executing checkpoint: %v", err)
		}

		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		return sqlDB.Close()
	}
	return nil
}

func GetDB() *gorm.DB {
	return current.Load()
}

func IsNotFound(err error) bool {
	return err == gorm.ErrRecordNotFound
}

func IsSQLiteDB(file io.ReaderAt) (bool, error) {
	signature := []byte("SQLite format 3\x00")
	buf := make([]byte, len(signature))
	_, err := file.ReadAt(buf, 0)
	if err != nil {
		return false, err
	}
	return bytes.Equal(buf, signature), nil
}

func Checkpoint() error {
	var busy, total, done int
	pool, err := GetDB().DB()
	if err != nil {
		return err
	}
	if err = pool.QueryRow("PRAGMA wal_checkpoint(FULL)").Scan(&busy, &total, &done); err != nil {
		return err
	}
	if busy != 0 || total != done {
		return fmt.Errorf("incomplete WAL checkpoint: %d/%d", done, total)
	}
	return nil
}

// Snapshot creates a private, consistent SQLite backup including WAL changes.
// The caller must defer cleanup even when transmitting the file fails.
func Snapshot() (*os.File, func(), error) {
	dir, err := os.MkdirTemp("", "xui-backup-*")
	if err != nil {
		return nil, nil, err
	}
	name := path.Join(dir, "x-ui.db")
	var file *os.File
	cleanup := func() {
		if file != nil {
			file.Close()
		}
		os.RemoveAll(dir)
	}
	pool, err := GetDB().DB()
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		err = backupSQLite(ctx, pool, name)
	}
	if err == nil {
		file, err = os.Open(name)
	}
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return file, cleanup, nil
}
func backupSQLite(ctx context.Context, pool *sql.DB, name string) error {
	dest, err := sql.Open("sqlite3", name)
	if err != nil {
		return err
	}
	defer dest.Close()
	dst, err := dest.Conn(ctx)
	if err != nil {
		return err
	}
	defer dst.Close()
	src, err := pool.Conn(ctx)
	if err != nil {
		return err
	}
	defer src.Close()
	return src.Raw(func(a any) error {
		return dst.Raw(func(b any) error {
			backup, err := b.(*sqlite3.SQLiteConn).Backup("main", a.(*sqlite3.SQLiteConn), "main")
			if err != nil {
				return err
			}
			for {
				if ctx.Err() != nil {
					backup.Finish()
					return ctx.Err()
				}
				done, err := backup.Step(256)
				if err != nil {
					backup.Finish()
					return err
				}
				if done {
					return backup.Finish()
				}
				time.Sleep(time.Millisecond)
			}
		})
	})
}

// ValidateSQLiteDB checks an uploaded database without changing the active global DB.
func ValidateSQLiteDB(dbPath string) error {
	if _, err := os.Stat(dbPath); err != nil {
		return err
	}
	gdb, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		return err
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	var count int
	if err := gdb.Raw("SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('users','settings','inbounds')").Scan(&count).Error; err != nil {
		return err
	}
	if count != 3 {
		return errors.New("not a panel database")
	}
	var res string
	if err := gdb.Raw("PRAGMA integrity_check;").Scan(&res).Error; err != nil {
		return err
	}
	if res != "ok" {
		return errors.New("sqlite integrity check failed: " + res)
	}
	return nil
}
