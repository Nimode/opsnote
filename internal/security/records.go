package security

import (
	"encoding/json"
	"encoding/pem"
	"fmt"
	"github.com/certimate-go/certimate/internal/securefs"
	"github.com/certimate-go/certimate/pkg/utils/redact"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	pbsecurity "github.com/pocketbase/pocketbase/tools/security"
	"os"
	"path/filepath"
	"strings"
)

var encryptedJSON = map[string][]string{"access": {"config"}, "workflow": {"graphDraft", "graphContent"}, "workflow_run": {"graph"}, "workflow_output": {"nodeConfig"}, "settings": {"content"}}

func scope(r *core.Record, field string) string {
	return r.Collection().Name + "/" + r.Id + "/" + field
}
func DecodeJSON(pb core.App, r *core.Record, field string, out any) error {
	var raw any
	if err := r.UnmarshalJSONField(field, &raw); err != nil {
		return err
	}
	if m, ok := raw.(map[string]any); ok {
		if v, ok := m["_sealed"].(string); ok {
			plain, err := Open(pb, v, scope(r, field))
			if err != nil {
				return err
			}
			return json.Unmarshal([]byte(plain), out)
		}
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}
func sealRecord(pb core.App, r *core.Record) error {
	if r.Id == "" {
		r.Set("id", pbsecurity.RandomStringWithAlphabet(15, "abcdefghijklmnopqrstuvwxyz0123456789"))
	}
	name := r.Collection().Name
	if name == "certificate" || name == "acme_accounts" {
		for _, field := range []string{"certificate", "issuerCertificate"} {
			v := r.GetString(field)
			if strings.Contains(v, "PRIVATE KEY") {
				var certs []byte
				rest := []byte(v)
				for len(rest) > 0 {
					block, next := pem.Decode(rest)
					if block == nil {
						break
					}
					if block.Type == "CERTIFICATE" {
						certs = append(certs, pem.EncodeToMemory(block)...)
					}
					rest = next
				}
				if len(certs) == 0 {
					return fmt.Errorf("证书公开字段中不允许包含私钥")
				}
				r.Set(field, string(certs))
			}
		}
		v := r.GetString("privateKey")
		if v == Mask {
			v = r.Original().GetString("privateKey")
		}
		sealed, err := Seal(pb, v, scope(r, "privateKey"))
		if err != nil {
			return err
		}
		r.Set("privateKey", sealed)
	}
	for _, field := range encryptedJSON[name] {
		var raw any
		if err := r.UnmarshalJSONField(field, &raw); err != nil {
			return err
		}
		if raw == nil {
			continue
		}
		if m, ok := raw.(map[string]any); ok && m["_sealed"] != nil {
			plain, err := Open(pb, fmt.Sprint(m["_sealed"]), scope(r, field))
			if err != nil {
				return err
			}
			_ = plain
			continue
		}
		b, err := json.Marshal(raw)
		if err != nil {
			return err
		}
		s, err := Seal(pb, string(b), scope(r, field))
		if err != nil {
			return err
		}
		r.Set(field, map[string]any{"_sealed": s})
	}
	return nil
}
func Bind(pb core.App) {
	bindWorkflowValidation(pb)
	bindAccessProtection(pb)
	names := []string{"certificate", "acme_accounts", "access", "workflow", "workflow_run", "workflow_output", "settings"}
	save := func(e *core.RecordEvent) error {
		if err := sealRecord(e.App, e.Record); err != nil {
			return err
		}
		return e.Next()
	}
	pb.OnRecordCreate(names...).BindFunc(save)
	pb.OnRecordUpdate(names...).BindFunc(save)
	pb.OnRecordEnrich(names...).BindFunc(func(e *core.RecordEnrichEvent) error {
		r := e.Record
		name := r.Collection().Name
		if name == "certificate" || name == "acme_accounts" {
			if r.GetString("privateKey") != "" {
				r.Set("privateKey", Mask)
			}
		}
		for _, f := range encryptedJSON[name] {
			var value any
			if err := DecodeJSON(e.App, r, f, &value); err != nil {
				return err
			}
			if name == "access" {
				m, _ := value.(map[string]any)
				safe := map[string]any{}
				for _, key := range []string{"host", "port", "serverRef", "username", "authMethod", "hostKeyFingerprint"} {
					if v, ok := m[key]; ok {
						safe[key] = v
					}
				}
				safe["_hasSecrets"] = true
				value = safe
			}
			r.Set(f, value)
		}
		return e.Next()
	})
}
func Initialize(pb core.App) error {
	// 已有密文时严禁自动生成替代密钥。
	sealed := false
	for _, collection := range []string{"certificate", "acme_accounts", "access", "workflow", "workflow_run", "workflow_output", "settings"} {
		fields := encryptedJSON[collection]
		if collection == "certificate" || collection == "acme_accounts" {
			fields = []string{"privateKey"}
		}
		for _, f := range fields {
			records, err := pb.FindRecordsByFilter(collection, f+" ~ {:prefix}", "", 1, 0, dbx.Params{"prefix": Prefix})
			if err != nil {
				return err
			}
			if len(records) > 0 {
				sealed = true
			}
		}
	}
	if err := ensureKeyState(pb); err != nil {
		return err
	}
	if err := ensureFactors(pb); err != nil {
		return err
	}
	state, err := keyStatus(pb)
	if err != nil {
		return err
	}
	any, err := hasFactors(pb)
	if err != nil {
		return err
	}
	pb.Store().Set("@opsnoteKeyFingerprint", state.Fingerprint)
	key, err := loadKey(pb, !sealed && !any && state.Fingerprint == "")
	defer clear(key)
	if err != nil {
		return err
	}
	if err := os.Setenv("OPSNOTE_MASTER_KEY_FILE", keyPath(pb)); err != nil {
		return err
	}
	if err := securefs.Harden(pb.DataDir(), true); err != nil {
		return err
	}
	err = pb.RunInTransaction(func(tx core.App) error {
		for _, name := range []string{"certificate", "acme_accounts", "access", "workflow", "workflow_run", "workflow_output", "settings"} {
			for offset := 0; ; offset += 200 {
				records, err := tx.FindRecordsByFilter(name, "", "id", 200, offset)
				if err != nil {
					return err
				}
				for _, r := range records {
					before, _ := json.Marshal(r.FieldsData())
					if err := sealRecord(tx, r); err != nil {
						return err
					}
					after, _ := json.Marshal(r.FieldsData())
					if string(before) != string(after) {
						if err := tx.Save(r); err != nil {
							return err
						}
					}
				}
				if len(records) < 200 {
					break
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err = rememberKey(pb, key); err != nil {
		return err
	}
	pb.Store().Set("@opsnoteKeyFingerprint", fingerprint(key))
	if err := SanitizeHistory(pb); err != nil {
		return err
	}
	markerPath := filepath.Join(pb.DataDir(), ".opsnote-security.json")
	var marker struct {
		SanitizedVersion int `json:"sanitizedVersion"`
	}
	if b, err := os.ReadFile(markerPath); err == nil {
		if err := json.Unmarshal(b, &marker); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if marker.SanitizedVersion < 1 {
		// 重建数据库并截断 WAL，清除迁移前在空闲页中残留的明文。
		if err := pb.Vacuum(); err != nil {
			return err
		}
		if _, err := pb.NonconcurrentDB().NewQuery("PRAGMA wal_checkpoint(TRUNCATE)").Execute(); err != nil {
			return err
		}
	}
	return os.WriteFile(markerPath, []byte(`{"encryptionVersion":1,"sanitizedVersion":1}`), 0600)
}
func SanitizeHistory(pb core.App) error {
	for offset := 0; ; offset += 200 {
		records, err := pb.FindRecordsByFilter("workflow_logs", "", "id", 200, offset)
		if err != nil {
			return err
		}
		for _, r := range records {
			var data any
			if err := r.UnmarshalJSONField("data", &data); err != nil {
				return err
			}
			message := redact.Text(r.GetString("message"))
			safe := redact.Value(data)
			before, _ := json.Marshal(data)
			after, _ := json.Marshal(safe)
			if message != r.GetString("message") || string(before) != string(after) {
				r.Set("message", message)
				r.Set("data", safe)
				if err := pb.Save(r); err != nil {
					return err
				}
			}
		}
		if len(records) < 200 {
			return nil
		}
	}
}
func IsSealed(v string) bool { return strings.HasPrefix(v, Prefix) }
