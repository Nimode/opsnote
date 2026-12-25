// Package adminsetup 仅为新数据库提供一次性的首个管理员创建流程。
package adminsetup

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/certimate-go/certimate/internal/securefs"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

func Strong(p string) bool {
	if utf8.RuneCountInString(p) < 8 || len(p) > 72 || !utf8.ValidString(p) || p != strings.TrimSpace(p) {
		return false
	}
	lower := strings.ToLower(p)
	for _, weak := range []string{"password123456", "admin123456", "qwerty123456", "1234567890", "opsnote123", "certimate123", "letmein123"} {
		if strings.Contains(lower, weak) {
			return false
		}
	}
	var kinds [4]bool
	for _, r := range p {
		switch {
		case unicode.IsControl(r):
			return false
		case unicode.IsUpper(r):
			kinds[0] = true
		case unicode.IsLower(r):
			kinds[1] = true
		case unicode.IsDigit(r):
			kinds[2] = true
		default:
			kinds[3] = true
		}
	}
	n := 0
	for _, ok := range kinds {
		if ok {
			n++
		}
	}
	return n >= 3
}

const (
	Policy          = "密码至少 8 个字符，不超过 72 字节，包含大小写字母、数字、符号中的至少三类，避开常用弱密码"
	DefaultUsername = "admin"
	DefaultPassword = "1234567890"
)

func Identity(name string) string {
	name = strings.TrimSpace(name)
	if name != "" && !strings.Contains(name, "@") {
		name += "@opsnote.local"
	}
	return name
}

func createRecord(pb core.App, name, password string) error {
	c, err := pb.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		return err
	}
	r := core.NewRecord(c)
	r.SetEmail(Identity(name))
	r.SetPassword(password)
	return pb.Save(r)
}

func Create(pb core.App, name, password string) error {
	if !Strong(password) {
		return errors.New(Policy)
	}
	return createRecord(pb, name, password)
}

// 首次建库若未指定环境变量密码，则写入默认管理员账号，登录后由强密码策略强制改密。
func Initial(pb core.App, name string) error {
	pass := os.Getenv("CERTIMATE_ADMIN_PASSWORD")
	if path := os.Getenv("CERTIMATE_ADMIN_PASSWORD_FILE"); path != "" {
		if pass != "" {
			return errors.New("初始化密码和密码文件只能配置一项")
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return errors.New("无法读取初始化密码文件")
		}
		defer clear(b)
		pass = strings.TrimRight(string(b), "\r\n")
		if pass == "" {
			return errors.New("初始化密码文件为空")
		}
	}
	if pass != "" {
		return Create(pb, name, pass)
	}
	if strings.TrimSpace(name) == "" {
		name = DefaultUsername
	}
	return createRecord(pb, name, DefaultPassword)
}

func EnsureDefault(pb core.App, key string) error {
	if !pb.HasTable("_opsnote_setup") {
		return nil
	}
	created := false
	err := pb.RunInTransaction(func(tx core.App) error {
		s, err := pending(tx)
		if err != nil || s == nil {
			return err
		}
		envUsername := strings.TrimSpace(os.Getenv("CERTIMATE_ADMIN_USERNAME"))
		if envUsername == "" {
			envUsername = DefaultUsername
		}
		if err = Initial(tx, envUsername); err != nil {
			return err
		}
		if _, err = tx.NonconcurrentDB().NewQuery("DELETE FROM _opsnote_setup WHERE id=1").Execute(); err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return err
	}
	if created {
		if key != "" {
			if err = os.Remove(Path(key)); err != nil && !os.IsNotExist(err) {
				pb.Logger().Warn("旧版初始化凭证文件清理失败")
			}
		}
		pb.Logger().Info("已创建默认管理员账号，请在首次登录后修改密码")
	}
	return nil
}
func EnsureTable(pb core.App) error {
	_, err := pb.NonconcurrentDB().NewQuery(`CREATE TABLE IF NOT EXISTS _opsnote_setup (
 id INTEGER PRIMARY KEY CHECK(id=1), digest TEXT NOT NULL DEFAULT '', expires INTEGER NOT NULL DEFAULT 0, failures INTEGER NOT NULL DEFAULT 0)`).Execute()
	return err
}

type state struct {
	Digest   string
	Expires  int64
	Failures int
}

func pending(pb core.App) (*state, error) {
	var rows []state
	err := pb.DB().NewQuery(`SELECT digest,expires,failures FROM _opsnote_setup WHERE id=1 AND NOT EXISTS(SELECT 1 FROM _superusers)`).All(&rows)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}
func Status(pb core.App) (bool, bool, error) {
	s, err := pending(pb)
	return s != nil, s != nil && s.Expires > time.Now().Unix() && s.Failures < 5, err
}
func digest(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
func Path(key string) string { return key + ".setup-token" }

func Issue(pb core.App, key string, renew bool) error {
	if err := EnsureTable(pb); err != nil {
		return err
	}
	return pb.RunInTransaction(func(tx core.App) error {
		s, err := pending(tx)
		if err != nil {
			return err
		}
		if s == nil {
			if renew {
				return errors.New("实例不处于初始化状态")
			}
			_, err = tx.NonconcurrentDB().NewQuery("DELETE FROM _opsnote_setup WHERE id=1").Execute()
			return err
		}
		if s.Digest != "" && !renew {
			return nil
		}
		dir := filepath.Dir(key)
		if err = os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		if err = securefs.Harden(dir, false); err != nil {
			return err
		}
		token := rand.Text() + rand.Text()
		f, err := os.CreateTemp(dir, ".setup-*")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		if err = securefs.Harden(f.Name(), false); err == nil {
			_, err = f.WriteString(token + "\n")
		}
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if err = os.Rename(f.Name(), Path(key)); err != nil {
			return err
		}
		_, err = tx.NonconcurrentDB().NewQuery("UPDATE _opsnote_setup SET digest={:digest}, expires={:expires}, failures=0 WHERE id=1").Bind(dbx.Params{"digest": digest(token), "expires": time.Now().Add(15 * time.Minute).Unix()}).Execute()
		return err
	})
}

var ErrInvalid = errors.New("初始化凭证无效、已过期或已达到尝试上限")
var ErrAdmin = fmt.Errorf("请检查账号和密码。%s", Policy)

func Complete(pb core.App, key, token, name, password string) error {
	accepted := false
	err := pb.RunInTransaction(func(tx core.App) error {
		s, err := pending(tx)
		if err != nil {
			return err
		}
		if s == nil || s.Failures >= 5 || s.Expires <= time.Now().Unix() {
			return nil
		}
		if subtle.ConstantTimeCompare([]byte(s.Digest), []byte(digest(strings.TrimSpace(token)))) != 1 {
			_, err = tx.NonconcurrentDB().NewQuery("UPDATE _opsnote_setup SET failures=failures+1 WHERE id=1").Execute()
			return err
		}
		if err = Create(tx, name, password); err != nil {
			return ErrAdmin
		}
		if _, err = tx.NonconcurrentDB().NewQuery("DELETE FROM _opsnote_setup WHERE id=1").Execute(); err != nil {
			return err
		}
		accepted = true
		return nil
	})
	if err != nil {
		return err
	}
	if !accepted {
		return ErrInvalid
	}
	if err = os.Remove(Path(key)); err != nil && !os.IsNotExist(err) {
		pb.Logger().Warn("初始化凭证已失效，需清理凭证文件")
	}
	pb.Logger().Info("首个管理员已创建，初始化入口已关闭")
	return nil
}
