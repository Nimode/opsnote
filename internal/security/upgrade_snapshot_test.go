package security_test

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/certimate-go/certimate/internal/adminsetup"
	"github.com/certimate-go/certimate/internal/securefs"
	"github.com/certimate-go/certimate/internal/security"
	"github.com/pocketbase/pocketbase/core"
)

// 只读打开源库，将一致性快照和密钥副本限制在测试目录。无需生产密码或任何外部服务。
func TestUpgradeSnapshot(t *testing.T) {
	source := os.Getenv("OPSNOTE_TEST_SOURCE_DB")
	keyFile := os.Getenv("OPSNOTE_TEST_SOURCE_KEY")
	if source == "" || keyFile == "" {
		t.Skip("需要指定只读升级验证源")
	}
	base := t.TempDir()
	if err := securefs.Harden(base, false); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(base, "data")
	dir := filepath.Join(base, "keys")
	for _, d := range []string{data, dir} {
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	key, err := os.ReadFile(keyFile)
	if err != nil || len(key) != 32 {
		t.Fatal("无法读取原密钥")
	}
	defer clear(key)
	target := filepath.Join(dir, "master.key")
	if err = os.WriteFile(target, key, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPSNOTE_MASTER_KEY_FILE", target)
	t.Setenv("CERTIMATE_ADMIN_PASSWORD", "Ignored-New-Fixture-Admin!")
	t.Setenv("CERTIMATE_ADMIN_PASSWORD_FILE", filepath.Join(base, "must-not-be-read"))
	path := filepath.ToSlash(source)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("VACUUM INTO ?", filepath.Join(data, "data.db")); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: data})
	defer pb.ResetBootstrapState()
	if err = pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	snapshot := func() map[string][32]byte {
		result := map[string][32]byte{}
		fields := map[string][]string{"_superusers": {"email", "password", "tokenKey"}, "access": {"config"}, "certificate": {"privateKey"}, "acme_accounts": {"privateKey"}, "workflow": {"graphDraft", "graphContent"}, "workflow_output": {"nodeConfig"}, "workflow_run": {"graph"}, "settings": {"content"}}
		for _, table := range []string{"servers", "websites", "domains"} {
			records, err := pb.FindAllRecords(table)
			if err != nil {
				t.Fatal("读取资产失败", table)
			}
			for _, r := range records {
				b, err := json.Marshal(r.FieldsData())
				if err != nil {
					t.Fatal("读取资产字段失败")
				}
				result[table+"/"+r.Id] = sha256.Sum256(b)
			}
		}
		for table, cols := range fields {
			records, err := pb.FindAllRecords(table)
			if err != nil {
				t.Fatalf("读取 %s 失败", table)
			}
			if table == "_superusers" && len(records) == 0 {
				t.Fatal("源库无管理员")
			}
			for _, r := range records {
				for _, c := range cols {
					v := r.GetString(c)
					if c == "password" {
						var hash string
						if err = pb.DB().NewQuery("SELECT password FROM _superusers WHERE id={:id}").Bind(map[string]any{"id": r.Id}).Row(&hash); err != nil || hash == "" {
							t.Fatal("无法读取管理员密码记录")
						}
						v = hash
					}
					result[table+"/"+r.Id+"/"+c] = sha256.Sum256([]byte(v))
				}
			}
		}
		return result
	}
	before := snapshot()
	if err = pb.RunAllMigrations(); err != nil {
		t.Fatal("迁移失败")
	}
	security.Bind(pb)
	security.BindAuth(pb)
	for round := 1; round <= 2; round++ {
		if err = security.Initialize(pb); err != nil {
			t.Fatalf("第 %d 次主密钥验证失败 %v", round, err)
		}
		if err = security.ConfigureAuthentication(pb); err != nil {
			t.Fatal("认证配置失败")
		}
		if pending, _, err := adminsetup.Status(pb); pending || err != nil {
			t.Fatal("旧库初始化入口未关闭")
		}
		after := snapshot()
		if !reflect.DeepEqual(before, after) {
			t.Fatal("原账号、密码、令牌密钥或业务字段变化")
		}
		b, err := os.ReadFile(target)
		if err != nil || !bytes.Equal(b, key) {
			t.Fatal("密钥副本发生变化")
		}
	}
	counts := map[string]int{}
	for name := range before {
		counts[strings.Split(name, "/")[0]]++
	}
	fmt.Println("两轮校验通过，字段数量", counts)
}
