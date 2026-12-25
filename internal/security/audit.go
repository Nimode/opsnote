package security

import (
	"errors"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/certimate-go/certimate/internal/rest/resp"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/hook"
	"github.com/pocketbase/pocketbase/tools/router"
	pbsecurity "github.com/pocketbase/pocketbase/tools/security"
)

const auditStoreKey = "@opsnoteAudit"
const auditAccountKey = "@opsnoteAuditAccount"
const auditResultKey = "@opsnoteAuditResult"
const auditRetentionDays = 7
const auditMaxPerKind = 10000

type auditEntry struct {
	ID        int64  `db:"id" json:"id"`
	Kind      string `db:"kind" json:"kind"`
	IP        string `db:"ip" json:"ip"`
	PeerIP    string `db:"peer_ip" json:"peerIP"`
	Account   string `db:"account" json:"account"`
	Method    string `db:"method" json:"method"`
	Path      string `db:"path" json:"path"`
	Status    int    `db:"status" json:"status"`
	Result    string `db:"result" json:"result"`
	FirstSeen int64  `db:"first_seen" json:"firstSeen"`
	LastSeen  int64  `db:"last_seen" json:"lastSeen"`
	Count     int64  `db:"count" json:"count"`
	Bucket    string `db:"bucket" json:"-"`
}

type auditStore struct {
	pb          core.App
	queue       chan auditEntry
	stop        chan struct{}
	done        chan struct{}
	once        sync.Once
	closed      atomic.Bool
	dropped     atomic.Uint64
	writeErrors atomic.Uint64
}

func initAuditStore(pb core.App) (*auditStore, error) {
	_, err := pb.NonconcurrentDB().NewQuery(`CREATE TABLE IF NOT EXISTS _opsnote_security_events (
 id INTEGER PRIMARY KEY AUTOINCREMENT, kind TEXT NOT NULL, ip TEXT NOT NULL, peer_ip TEXT NOT NULL,
 account TEXT NOT NULL, method TEXT NOT NULL, path TEXT NOT NULL, status INTEGER NOT NULL, result TEXT NOT NULL,
 first_seen INTEGER NOT NULL, last_seen INTEGER NOT NULL, count INTEGER NOT NULL, bucket TEXT NOT NULL,
 UNIQUE(kind,ip,peer_ip,account,method,path,status,result,bucket))`).Execute()
	if err != nil {
		return nil, err
	}
	_, err = pb.NonconcurrentDB().NewQuery(`CREATE INDEX IF NOT EXISTS idx_opsnote_security_events_kind_time ON _opsnote_security_events(kind,last_seen DESC,id DESC)`).Execute()
	if err != nil {
		return nil, err
	}
	s := &auditStore{pb: pb, queue: make(chan auditEntry, 2048), stop: make(chan struct{}), done: make(chan struct{})}
	if err := s.write(nil, time.Now()); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *auditStore) enqueue(entry auditEntry) {
	if s.closed.Load() {
		s.dropped.Add(1)
		return
	}
	select {
	case s.queue <- entry:
	default:
		s.dropped.Add(1)
	}
}

func (s *auditStore) write(batch []auditEntry, now time.Time) error {
	return s.pb.RunInTransaction(func(tx core.App) error {
		for _, e := range batch {
			_, err := tx.NonconcurrentDB().NewQuery(`INSERT INTO _opsnote_security_events
 (kind,ip,peer_ip,account,method,path,status,result,first_seen,last_seen,count,bucket)
 VALUES({:kind},{:ip},{:peer},{:account},{:method},{:path},{:status},{:result},{:first},{:last},{:count},{:bucket})
 ON CONFLICT(kind,ip,peer_ip,account,method,path,status,result,bucket)
 DO UPDATE SET last_seen=MAX(last_seen,excluded.last_seen),first_seen=MIN(first_seen,excluded.first_seen),count=count+excluded.count`).Bind(dbx.Params{
				"kind": e.Kind, "ip": e.IP, "peer": e.PeerIP, "account": e.Account, "method": e.Method, "path": e.Path,
				"status": e.Status, "result": e.Result, "first": e.FirstSeen, "last": e.LastSeen, "count": e.Count, "bucket": e.Bucket,
			}).Execute()
			if err != nil {
				return err
			}
		}
		if _, err := tx.NonconcurrentDB().NewQuery(`DELETE FROM _opsnote_security_events WHERE last_seen < {:cutoff}`).Bind(dbx.Params{"cutoff": now.Add(-auditRetentionDays * 24 * time.Hour).UnixMilli()}).Execute(); err != nil {
			return err
		}
		for _, kind := range []string{"login", "access"} {
			if _, err := tx.NonconcurrentDB().NewQuery(`DELETE FROM _opsnote_security_events WHERE kind={:kind} AND id NOT IN
 (SELECT id FROM _opsnote_security_events WHERE kind={:kind} ORDER BY last_seen DESC,id DESC LIMIT {:limit})`).Bind(dbx.Params{"kind": kind, "limit": auditMaxPerKind}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *auditStore) run() {
	defer close(s.done)
	flushTimer := time.NewTicker(500 * time.Millisecond)
	defer flushTimer.Stop()
	cleanTimer := time.NewTicker(time.Minute)
	defer cleanTimer.Stop()
	batch := make([]auditEntry, 0, 128)
	flush := func(force bool) {
		if len(batch) == 0 && !force {
			return
		}
		if err := s.write(batch, time.Now()); err != nil {
			s.writeErrors.Add(1)
			s.dropped.Add(uint64(len(batch)))
			s.pb.Logger().Error("IP 访问记录写入失败")
		}
		batch = batch[:0]
	}
	for {
		select {
		case entry := <-s.queue:
			batch = append(batch, entry)
			if len(batch) >= 128 {
				flush(false)
			}
		case <-flushTimer.C:
			flush(false)
		case <-cleanTimer.C:
			flush(true)
		case <-s.stop:
			for {
				select {
				case entry := <-s.queue:
					batch = append(batch, entry)
					if len(batch) >= 128 {
						flush(false)
					}
				default:
					flush(false)
					return
				}
			}
		}
	}
}

func (s *auditStore) close() {
	s.once.Do(func() { s.closed.Store(true); close(s.stop) })
	<-s.done
}

func loginRequest(e *core.RequestEvent) bool {
	path := strings.TrimSuffix(e.Request.URL.Path, "/")
	return e.Request.Method == http.MethodPost && (strings.HasSuffix(path, "/auth-with-password") || strings.HasSuffix(path, "/auth-with-otp") || strings.HasSuffix(path, "/auth-with-oauth2"))
}

func makeAuditEntry(e *core.RequestEvent, err error, now time.Time) auditEntry {
	status := e.Status()
	if !e.Written() && err != nil {
		status = router.ToApiError(err).Status
	}
	if status == 0 {
		status = http.StatusOK
	}
	entry := auditEntry{Kind: "access", IP: verifiedClientIP(e), PeerIP: e.RemoteIP(), Method: e.Request.Method, Status: status, Result: "allowed", FirstSeen: now.UnixMilli(), LastSeen: now.UnixMilli(), Count: 1, Bucket: now.UTC().Format("200601021504")}
	// 使用路由模板，不保存原始 URL、查询参数、请求体或认证头。
	entry.Path = e.Request.Pattern
	if i := strings.IndexByte(entry.Path, ' '); i >= 0 {
		entry.Path = entry.Path[i+1:]
	}
	if entry.Path == "" {
		entry.Path = "/（未匹配路由）"
	}
	if e.Auth != nil {
		entry.Account = e.Auth.Email()
	}
	if status >= 400 {
		entry.Result = "failed"
	}
	if status == 401 || status == 403 || status == 429 {
		entry.Result = "blocked"
	}
	if loginRequest(e) {
		entry.Kind = "login"
		entry.Result = "failed"
		entry.Account = ""
		entry.Bucket = pbsecurity.RandomString(24)
		if account, ok := e.Get(auditAccountKey).(string); ok {
			entry.Account = account
		}
		if result, ok := e.Get(auditResultKey).(string); ok {
			entry.Result = result
		}
		if status == 403 || status == 429 {
			entry.Result = "blocked"
		}
	}
	entry.Method = auditText(entry.Method, 16)
	entry.Path = auditText(entry.Path, 512)
	entry.Account = auditText(entry.Account, 254)
	return entry
}

func auditText(value string, limit int) string {
	if len(value) > limit {
		value = value[:limit]
	}
	return strings.ToValidUTF8(value, "")
}

func bindAudit(pb core.App) {
	pb.OnRecordAuthWithPasswordRequest().BindFunc(func(e *core.RecordAuthWithPasswordRequestEvent) error {
		if e.Record != nil {
			e.Set(auditAccountKey, e.Record.Email())
		}
		return e.Next()
	})
	pb.OnRecordAuthRequest().BindFunc(func(e *core.RecordAuthRequestEvent) error {
		e.Set(auditAccountKey, e.Record.Email())
		err := e.Next()
		if errors.Is(err, apis.ErrMFA) {
			e.Set(auditResultKey, "mfa_required")
		} else if err == nil && e.Status() >= 200 && e.Status() < 300 {
			e.Set(auditResultKey, "success")
		}
		return err
	})
	pb.OnServe().BindFunc(func(e *core.ServeEvent) error {
		s, err := initAuditStore(e.App)
		if err != nil {
			return err
		}
		e.App.Store().Set(auditStoreKey, s)
		go s.run()
		e.Router.Bind(&hook.Handler[*core.RequestEvent]{Id: "opsnoteIPAudit", Priority: -2100, Func: func(r *core.RequestEvent) error {
			err := r.Next()
			if r.Request.URL.Path != "/api/health" {
				s.enqueue(makeAuditEntry(r, err, time.Now()))
			}
			return err
		}})
		return e.Next()
	})
	pb.OnTerminate().BindFunc(func(e *core.TerminateEvent) error {
		if s, ok := e.App.Store().Get(auditStoreKey).(*auditStore); ok {
			s.close()
		}
		return e.Next()
	})
}

func bindAuditRoutes(group *router.RouterGroup[*core.RequestEvent]) {
	group.GET("/ip-records", func(e *core.RequestEvent) error {
		kind := e.Request.URL.Query().Get("kind")
		if kind != "login" && kind != "access" {
			return e.BadRequestError("请选择登录或访问记录", nil)
		}
		page, _ := strconv.Atoi(e.Request.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		if page > 1000 {
			page = 1000
		}
		params := dbx.Params{"kind": kind, "cutoff": time.Now().Add(-auditRetentionDays * 24 * time.Hour).UnixMilli()}
		where := "kind={:kind} AND last_seen>={:cutoff}"
		if raw := strings.TrimSpace(e.Request.URL.Query().Get("ip")); raw != "" {
			ip, err := netip.ParseAddr(raw)
			if err != nil || ip.Zone() != "" {
				return e.BadRequestError("请输入完整有效 IP", nil)
			}
			where += " AND ip={:ip}"
			params["ip"] = ip.Unmap().String()
		}
		if result := e.Request.URL.Query().Get("result"); result != "" {
			if result != "success" && result != "failed" && result != "blocked" && result != "mfa_required" && result != "allowed" {
				return e.BadRequestError("记录结果不正确", nil)
			}
			where += " AND result={:result}"
			params["result"] = result
		}
		var total int
		if err := e.App.DB().NewQuery("SELECT count(*) FROM _opsnote_security_events WHERE " + where).Bind(params).Row(&total); err != nil {
			return err
		}
		items := []auditEntry{}
		params["offset"] = (page - 1) * 20
		if err := e.App.DB().NewQuery("SELECT * FROM _opsnote_security_events WHERE " + where + " ORDER BY last_seen DESC,id DESC LIMIT 20 OFFSET {:offset}").Bind(params).All(&items); err != nil {
			return err
		}
		var dropped, writeErrors uint64
		if s, ok := e.App.Store().Get(auditStoreKey).(*auditStore); ok {
			dropped = s.dropped.Load()
			writeErrors = s.writeErrors.Load()
		}
		e.Response.Header().Set("Cache-Control", "no-store")
		return resp.Ok(e, map[string]any{"items": items, "total": total, "page": page, "pageSize": 20, "retentionDays": auditRetentionDays, "maxPerKind": auditMaxPerKind, "dropped": dropped, "writeErrors": writeErrors})
	})
}
