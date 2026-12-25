package security

import (
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

var errLoginLimited = errors.New("login temporarily limited")

// attempts 为真实管理员预占校验额度；账号状态由数据库保存，不缓存任意输入的身份。
type attempts struct {
	sync.Mutex
	active map[string]bool
	slots  chan struct{}
}
type attempt struct {
	Start        int64 `db:"started_at"`
	BlockedUntil int64 `db:"blocked_until"`
	Failures     int   `db:"failures"`
}

func initAttemptStore(pb core.App) error {
	_, err := pb.NonconcurrentDB().NewQuery(`CREATE TABLE IF NOT EXISTS _opsnote_login_attempts (
 account_id TEXT PRIMARY KEY REFERENCES _superusers(id) ON DELETE CASCADE,
 started_at INTEGER NOT NULL, failures INTEGER NOT NULL, blocked_until INTEGER NOT NULL)`).Execute()
	return err
}
func readAttempt(pb core.App, key string) (attempt, error) {
	var row attempt
	err := pb.DB().NewQuery("SELECT started_at,failures,blocked_until FROM _opsnote_login_attempts WHERE account_id={:id}").Bind(dbx.Params{"id": key}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return attempt{}, nil
	}
	return row, err
}
func (a *attempts) begin(pb core.App, key string, now time.Time) (func(), error) {
	a.Lock()
	if a.slots == nil {
		a.slots = make(chan struct{}, 4)
		a.active = map[string]bool{}
	}
	if key != "" && a.active[key] {
		a.Unlock()
		return nil, errLoginLimited
	}
	select {
	case a.slots <- struct{}{}:
	default:
		a.Unlock()
		return nil, errLoginLimited
	}
	if key != "" {
		a.active[key] = true
	}
	a.Unlock()
	var once sync.Once
	release := func() { once.Do(func() { a.Lock(); delete(a.active, key); <-a.slots; a.Unlock() }) }
	if key == "" {
		return release, nil
	}
	// 校验前持久化一次尝试，进程中断也不会丢失已占用的失败额度。
	err := pb.RunInTransaction(func(tx core.App) error {
		row, err := readAttempt(tx, key)
		if err != nil {
			return err
		}
		if row.BlockedUntil > now.Unix() {
			return errLoginLimited
		}
		if row.Start == 0 || now.Unix()-row.Start >= 15*60 {
			row = attempt{Start: now.Unix()}
		}
		row.Failures++
		if row.Failures >= 5 {
			delay := row.Failures - 4
			if delay > 5 {
				delay = 5
			}
			row.BlockedUntil = now.Add(time.Duration(delay) * time.Minute).Unix()
		}
		_, err = tx.NonconcurrentDB().NewQuery(`INSERT INTO _opsnote_login_attempts(account_id,started_at,failures,blocked_until)
   VALUES({:id},{:start},{:failures},{:blocked}) ON CONFLICT(account_id) DO UPDATE SET
   started_at=excluded.started_at,failures=excluded.failures,blocked_until=excluded.blocked_until`).Bind(dbx.Params{"id": key, "start": row.Start, "failures": row.Failures, "blocked": row.BlockedUntil}).Execute()
		return err
	})
	if err != nil {
		release()
		return nil, err
	}
	return release, nil
}
func (a *attempts) success(pb core.App, key string) error {
	if key == "" {
		return nil
	}
	_, err := pb.NonconcurrentDB().NewQuery("DELETE FROM _opsnote_login_attempts WHERE account_id={:id}").Bind(dbx.Params{"id": key}).Execute()
	return err
}
