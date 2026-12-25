package migrations

import (
	"errors"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// 新增两张台账表：
//   - servers  服务器记录（含分组、标签、到期日）
//   - websites 网址记录（含端口、账密、所属服务器）
//
// 说明：
//   - 两张表的 API 规则保持默认（null），即仅已登录的超级用户可读写；
//     Certimate 的管理界面正是以超级用户身份访问，因此无需额外配置。
//   - 与上游既有迁移保持一致，down 返回 ErrUnsupported（不可回滚）。
func init() {
	m.Register(func(app core.App) error {
		jsonData := `[
			{
				"fields": [
					{
						"autogeneratePattern": "[a-z0-9]{15}",
						"hidden": false,
						"id": "text3208210256",
						"max": 15,
						"min": 15,
						"name": "id",
						"pattern": "^[a-z0-9]+$",
						"presentable": false,
						"primaryKey": true,
						"required": true,
						"system": true,
						"type": "text"
					},
					{
						"autogeneratePattern": "",
						"hidden": false,
						"id": "srvname001",
						"max": 64,
						"min": 0,
						"name": "name",
						"pattern": "",
						"presentable": true,
						"primaryKey": false,
						"required": true,
						"system": false,
						"type": "text"
					},
					{
						"autogeneratePattern": "",
						"hidden": false,
						"id": "srvhost001",
						"max": 255,
						"min": 0,
						"name": "host",
						"pattern": "",
						"presentable": false,
						"primaryKey": false,
						"required": true,
						"system": false,
						"type": "text"
					},
					{
						"hidden": false,
						"id": "srvport001",
						"max": 65535,
						"min": 1,
						"name": "sshPort",
						"onlyInt": true,
						"presentable": false,
						"required": false,
						"system": false,
						"type": "number"
					},
					{
						"autogeneratePattern": "",
						"hidden": false,
						"id": "srvprov001",
						"max": 64,
						"min": 0,
						"name": "provider",
						"pattern": "",
						"presentable": false,
						"primaryKey": false,
						"required": false,
						"system": false,
						"type": "text"
					},
					{
						"autogeneratePattern": "",
						"hidden": false,
						"id": "srvregi001",
						"max": 64,
						"min": 0,
						"name": "region",
						"pattern": "",
						"presentable": false,
						"primaryKey": false,
						"required": false,
						"system": false,
						"type": "text"
					},
					{
						"autogeneratePattern": "",
						"hidden": false,
						"id": "srvgrp0001",
						"max": 64,
						"min": 0,
						"name": "groupName",
						"pattern": "",
						"presentable": false,
						"primaryKey": false,
						"required": false,
						"system": false,
						"type": "text"
					},
					{
						"hidden": false,
						"id": "srvexpi001",
						"max": "",
						"min": "",
						"name": "expireAt",
						"presentable": false,
						"required": false,
						"system": false,
						"type": "date"
					},
					{
						"hidden": false,
						"id": "srvtags001",
						"maxSize": 2000000,
						"name": "tags",
						"presentable": false,
						"required": false,
						"system": false,
						"type": "json"
					},
					{
						"autogeneratePattern": "",
						"hidden": false,
						"id": "srvrema001",
						"max": 0,
						"min": 0,
						"name": "remark",
						"pattern": "",
						"presentable": false,
						"primaryKey": false,
						"required": false,
						"system": false,
						"type": "text"
					},
					{
						"hidden": false,
						"id": "autodate2990389176",
						"name": "created",
						"onCreate": true,
						"onUpdate": false,
						"presentable": false,
						"system": false,
						"type": "autodate"
					},
					{
						"hidden": false,
						"id": "autodate3332085495",
						"name": "updated",
						"onCreate": true,
						"onUpdate": true,
						"presentable": false,
						"system": false,
						"type": "autodate"
					}
				],
				"id": "srvc0l1a2b3c4d5",
				"indexes": [
					"CREATE INDEX \"idx_servers_host\" ON \"servers\" (\"host\")",
					"CREATE INDEX \"idx_servers_groupName\" ON \"servers\" (\"groupName\")",
					"CREATE INDEX \"idx_servers_expireAt\" ON \"servers\" (\"expireAt\")"
				],
				"name": "servers",
				"system": false,
				"type": "base"
			},
			{
				"fields": [
					{
						"autogeneratePattern": "[a-z0-9]{15}",
						"hidden": false,
						"id": "text3208210256",
						"max": 15,
						"min": 15,
						"name": "id",
						"pattern": "^[a-z0-9]+$",
						"presentable": false,
						"primaryKey": true,
						"required": true,
						"system": true,
						"type": "text"
					},
					{
						"autogeneratePattern": "",
						"hidden": false,
						"id": "webname001",
						"max": 64,
						"min": 0,
						"name": "name",
						"pattern": "",
						"presentable": true,
						"primaryKey": false,
						"required": true,
						"system": false,
						"type": "text"
					},
					{
						"autogeneratePattern": "",
						"hidden": false,
						"id": "weburl0001",
						"max": 512,
						"min": 0,
						"name": "url",
						"pattern": "^https?://.+",
						"presentable": false,
						"primaryKey": false,
						"required": true,
						"system": false,
						"type": "text"
					},
					{
						"autogeneratePattern": "",
						"hidden": false,
						"id": "webdoma001",
						"max": 255,
						"min": 0,
						"name": "domain",
						"pattern": "",
						"presentable": false,
						"primaryKey": false,
						"required": true,
						"system": false,
						"type": "text"
					},
					{
						"hidden": false,
						"id": "webport001",
						"max": 65535,
						"min": 1,
						"name": "port",
						"onlyInt": true,
						"presentable": false,
						"required": false,
						"system": false,
						"type": "number"
					},
					{
						"cascadeDelete": false,
						"collectionId": "srvc0l1a2b3c4d5",
						"hidden": false,
						"id": "websrvr001",
						"maxSelect": 1,
						"minSelect": 0,
						"name": "serverRef",
						"presentable": false,
						"required": false,
						"system": false,
						"type": "relation"
					},
					{
						"autogeneratePattern": "",
						"hidden": false,
						"id": "webuser001",
						"max": 255,
						"min": 0,
						"name": "loginUsername",
						"pattern": "",
						"presentable": false,
						"primaryKey": false,
						"required": false,
						"system": false,
						"type": "text"
					},
					{
						"autogeneratePattern": "",
						"hidden": false,
						"id": "webpass001",
						"max": 4096,
						"min": 0,
						"name": "loginPassword",
						"pattern": "",
						"presentable": false,
						"primaryKey": false,
						"required": false,
						"system": false,
						"type": "text"
					},
					{
						"hidden": false,
						"id": "webexpi001",
						"max": "",
						"min": "",
						"name": "domainExpireAt",
						"presentable": false,
						"required": false,
						"system": false,
						"type": "date"
					},
					{
						"hidden": false,
						"id": "webtags001",
						"maxSize": 2000000,
						"name": "tags",
						"presentable": false,
						"required": false,
						"system": false,
						"type": "json"
					},
					{
						"autogeneratePattern": "",
						"hidden": false,
						"id": "webrema001",
						"max": 0,
						"min": 0,
						"name": "remark",
						"pattern": "",
						"presentable": false,
						"primaryKey": false,
						"required": false,
						"system": false,
						"type": "text"
					},
					{
						"hidden": false,
						"id": "autodate2990389176",
						"name": "created",
						"onCreate": true,
						"onUpdate": false,
						"presentable": false,
						"system": false,
						"type": "autodate"
					},
					{
						"hidden": false,
						"id": "autodate3332085495",
						"name": "updated",
						"onCreate": true,
						"onUpdate": true,
						"presentable": false,
						"system": false,
						"type": "autodate"
					}
				],
				"id": "webs1a2b3c4d5e6",
				"indexes": [
					"CREATE INDEX \"idx_websites_domain\" ON \"websites\" (\"domain\")",
					"CREATE INDEX \"idx_websites_serverRef\" ON \"websites\" (\"serverRef\")"
				],
				"name": "websites",
				"system": false,
				"type": "base"
			}
		]`

		return app.ImportCollectionsByMarshaledJSON([]byte(jsonData), false)
	}, func(app core.App) error {
		return errors.ErrUnsupported
	})
}
