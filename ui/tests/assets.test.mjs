/* global globalThis: readonly */
import assert from "node:assert/strict";
import { Buffer } from "node:buffer";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import { URL, URLSearchParams } from "node:url";

import { createInstance } from "i18next";
import PocketBase, { BaseAuthStore } from "pocketbase";
import ts from "typescript";

const require = createRequire(import.meta.url);

function loadSource(path, mocks = {}, globals = {}) {
  const source = readFileSync(new URL(path, import.meta.url), "utf8");
  const { outputText } = ts.transpileModule(source, {
    fileName: path,
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
      jsx: ts.JsxEmit.ReactJSX,
      esModuleInterop: true,
    },
  });
  const mod = { exports: {} };
  const load = (name) => (Object.hasOwn(mocks, name) ? mocks[name] : require(name));
  new Function("require", "module", "exports", ...Object.keys(globals), outputText)(load, mod, mod.exports, ...Object.values(globals));
  return mod.exports;
}

const asset = loadSource("../src/domain/asset.ts");
const { trimFormValues } = loadSource("../src/utils/form.ts");

test("RFC 2136 校验 TSIG 配对，允许同时留空和 GSS 模式", () => {
  const { default: fields } = loadSource("../src/components/access/forms/AccessConfigFieldsProviderRFC2136.tsx", {
    antd: {},
    "antd-zod": {},
    "@/components/Show": {},
    "@/utils/validator": { isHostname: () => true, isPortNumber: () => true },
    "./_context": {},
  });
  const schema = fields.getSchema({ i18n: { t: (key) => key } });
  const initial = fields.getInitialValues();
  assert.ok(schema.safeParse(initial).success);
  assert.ok(schema.safeParse({ ...initial, tsigKey: "key", tsigSecret: "fixture" }).success);
  assert.ok(schema.safeParse({ ...initial, tsigAlgorithm: "gss-tsig.", tsigKey: "old" }).success);
  for (const partial of [{ tsigKey: "key" }, { tsigSecret: "fixture" }]) {
    const result = schema.safeParse({ ...initial, ...partial });
    assert.equal(result.success, false);
    assert.deepEqual(
      result.error.issues.map((issue) => issue.path[0]),
      ["tsigKey", "tsigSecret"]
    );
  }
});

test("编辑授权校验或保存失败时保留抽屉，成功后再关闭或提示", async () => {
  const harness = hookHarness();
  const events = [];
  let phase = "invalid";
  const form = {
    validateFields: async () => {
      if (phase === "invalid") throw new Error("invalid");
      return { provider: "ssh" };
    },
  };
  const { default: Drawer } = loadSource("../src/components/access/AccessEditDrawer.tsx", {
    react: harness.react,
    "react-i18next": { useTranslation: () => ({ t: (key) => key }) },
    "@tabler/icons-react": { IconChevronDown: "Down", IconX: "X" },
    ahooks: { useControllableValue: () => [true, (open) => events.push(open)], useRequest: () => ({ data: ["ssh"] }) },
    antd: {
      Form: { useForm: () => [form], useWatch: () => "ssh" },
      App: {
        useApp: () => ({
          message: { warning: () => events.push("invalid"), success: () => events.push("saved") },
          notification: { error: () => events.push("error") },
        }),
      },
      Drawer: "Drawer",
      Flex: "Flex",
      Space: { Compact: "Compact" },
      Dropdown: "Dropdown",
      Button: "Button",
      Tooltip: "Tooltip",
    },
    "@/api/accesses": {},
    "@/api/notifications": {},
    "@/components/provider/AccessProviderPicker": {},
    "@/components/Show": {},
    "@/domain/provider": { ACCESS_USAGES: {} },
    "@/hooks": { useTriggerElement: () => null, useZustandShallowSelector: () => null },
    "@/stores/access": {
      useAccessesStore: () => ({
        updateAccess: async (data) => {
          if (phase === "failed") throw new Error("failed");
          return data;
        },
      }),
    },
    "@/utils/error": { unwrapErrMsg: (err) => err.message },
    "@/utils/form": { applyTrimmedFormValues: () => {} },
    "./AccessForm": { useProviderFilterByUsage: () => null },
  });
  const view = harness.render(() => Drawer({ mode: "modify", data: { id: "test" }, afterSubmit: (record) => events.push(record.id) }));
  const footer = findElement(view, (el) => el.type === "Drawer").props.footer;
  const save = findElement(footer, (el) => el.props?.children === "common.button.save").props.onClick;
  const stay = findElement(footer, (el) => el.type === "Dropdown").props.menu.items[0].onClick;
  assert.equal(findElement(footer, (el) => el.props?.children === "测试连接").props.disabled, false);
  await save();
  phase = "failed";
  await stay();
  assert.deepEqual(events, ["invalid", "error"]);
  phase = "ok";
  await stay();
  await save();
  assert.deepEqual(events, ["invalid", "error", "test", "saved", "test", false]);
});

test("定时预览保留服务器时间与偏移，校验五字段表达式", () => {
  const { formatCronExecution, validateCronExpression } = loadSource("../src/utils/cron.ts");
  assert.equal(formatCronExecution("2027-02-01T09:00:00+08:00"), "2027-02-01 09:00:00 +08:00");
  assert.equal(formatCronExecution("2027-02-01T09:00:00Z"), "2027-02-01 09:00:00 +00:00");
  assert.ok(validateCronExpression("0 9 1 * 1"));
  assert.ok(validateCronExpression("0,15 9-12/2 * * 1-5"));
  for (const invalid of [" 0 9 * * *", "0 9 * * 7", "0 9 * * 1foo", "0 9 * * */", "0 9 * * 4-2"]) {
    assert.equal(validateCronExpression(invalid), false, invalid);
  }
});

test("内置通知在中英文界面中保留工作流占位符", async () => {
  const { getBuiltinNotifyTemplates } = loadSource("../src/domain/preset-templates.ts");
  for (const language of ["zh", "en"]) {
    const preset = JSON.parse(readFileSync(new URL(`../src/i18n/resources/${language}/nls.preset.json`, import.meta.url), "utf8"));
    const i18n = createInstance();
    await i18n.init({ lng: language, resources: { [language]: { translation: { preset } } } });

    const templates = getBuiltinNotifyTemplates(i18n.t);
    for (const template of templates) {
      assert.match(template.subject, /\{\{ \$workflow\.name \}\}/);
      assert.match(template.message, /\{\{ \$run\.id \}\}/);
    }
    assert.match(templates.find((template) => template.id === "certificate_expiring").message, /\{\{ \$certificate\.daysLeft \}\}/);
    assert.match(templates.find((template) => template.id === "workflow_failed").message, /\{\{ \$error\.message \}\}/);
  }
});

test("预设模板标签跟随 URL，切换时保留其他参数", () => {
  const harness = hookHarness();
  const originalParams = new URLSearchParams("usage=script&source=dashboard");
  let searchParams = originalParams;
  const { default: PresetList } = loadSource("../src/pages/presets/PresetList.tsx", {
    react: harness.react,
    "react-i18next": { useTranslation: () => ({ t: (key) => key }) },
    "react-router-dom": {
      useSearchParams: () => [
        searchParams,
        (next) => {
          searchParams = typeof next === "function" ? next(searchParams) : next;
        },
      ],
    },
    antd: { Tabs: "Tabs" },
    "@/components/Show": Object.assign(() => null, { Case: "Case" }),
    "@/components/preset/BuiltinPresetList": () => null,
    "@/domain/preset-templates": { getBuiltinNotifyTemplates: () => [], getBuiltinPostDeployTemplates: () => [] },
    "./PresetListNotifyTemplates": () => null,
    "./PresetListScriptTemplates": () => null,
  });
  const tabs = () => findElement(harness.render(PresetList), (element) => element.type === "Tabs").props;

  assert.equal(tabs().activeKey, "script");
  tabs().onChange("notification");
  assert.equal(tabs().activeKey, "notification");
  assert.equal(searchParams.get("source"), "dashboard");
  assert.equal(originalParams.get("usage"), "script");

  searchParams = originalParams;
  assert.equal(tabs().activeKey, "script");
  searchParams = new URLSearchParams("usage=unknown");
  assert.equal(tabs().activeKey, "notification");
});

test("工作流输入候选保留当前路径前序节点，排除旁路输出、未来节点和停用节点", () => {
  const { getAllPreviousNodes } = loadSource("../src/components/workflow/designer/_util.ts", {
    "@/domain/workflow": { duplicateNode: (node) => node },
  });
  const n = (id, type, blocks = [], disabled = false) => ({ id, type, data: { disabled }, blocks });
  const graph = {
    nodes: [
      n("start", "start"),
      n("source", "bizUpload"),
      n("disabled", "bizUpload", [], true),
      n("condition", "condition", [
        n("branchA", "branchBlock", [n("onlyA", "bizUpload"), n("consumerA", "bizDeploy")]),
        n("branchB", "branchBlock", [n("onlyB", "bizUpload"), n("consumerB", "bizDeploy")]),
      ]),
      n("outside", "bizDeploy"),
      n("future", "bizUpload"),
      n("end", "end"),
    ],
  };
  const document = { toJSON: () => graph, getNode: (id) => ({ id, isStart: id === "start", document }) };
  const previous = (id) => getAllPreviousNodes({ id, document }).map((node) => node.id);
  assert.deepEqual(previous("consumerA"), ["onlyA", "source"]);
  assert.deepEqual(previous("consumerB"), ["onlyB", "branchA", "source"]);
  assert.deepEqual(previous("outside"), ["condition", "source"]);
  assert.ok(!previous("consumerB").includes("onlyA"));
  assert.ok(!previous("outside").includes("onlyA"));
  assert.ok(!previous("outside").includes("disabled"));
  assert.ok(!previous("outside").includes("future"));
});

test("SSL 列表显示已录入和申请签发的证书，并保留服务端分页与筛选", async () => {
  const harness = hookHarness();
  const client = new PocketBase("http://127.0.0.1");
  const calls = [];
  const imported = { id: "imported", source: "upload", subjectName: "imported.example.com" };
  const issued = { id: "issued", source: "request", subjectName: "issued.example.com", workflowRef: "workflow" };
  client.collection("certificate").getList = async (...args) => {
    calls.push(args);
    return { items: [imported, issued], totalItems: 16 };
  };
  const certificates = loadSource("../src/repository/certificate.ts", {
    "./_pocketbase": { COLLECTION_NAME_CERTIFICATE: "certificate", getPocketBase: () => client },
  });
  let pendingRequest;
  const params = new URLSearchParams("keyword=example.com&state=expired&page=3&perPage=7");
  const { default: CertificateList } = loadSource("../src/pages/certificates/CertificateList.tsx", {
    react: harness.react,
    "react-i18next": { useTranslation: () => ({ t: (key) => key }) },
    "react-router-dom": { useNavigate: () => {}, useNavigation: () => ({ state: "idle" }), useSearchParams: () => [params, () => {}] },
    "@tabler/icons-react": { IconReload: "IconReload", IconCertificate: "IconCertificate" },
    ahooks: { useMount: () => {}, useRequest: (request, { onSuccess }) => ({ run: () => (pendingRequest = request().then(onSuccess)) }) },
    antd: {
      App: { useApp: () => ({}) },
      Button: "Button",
      Input: { Search: "Search" },
      Segmented: "Segmented",
      Table: "Table",
      Typography: { Text: "Text", Link: "Link" },
      theme: { useToken: () => ({ token: {} }) },
    },
    "@/api/certificates": {},
    "@/components/certificate/CertificateDetailDrawer": Object.assign(() => null, { useDrawer: () => ({}) }),
    "@/components/Empty": () => null,
    "@/components/Show": () => null,
    "@/domain/certificate": loadSource("../src/domain/certificate.ts"),
    "@/hooks": { useAppSettings: () => ({ appSettings: {} }), useZustandShallowSelector: () => {} },
    "@/repository/certificate": certificates,
    "@/stores/settings": { usePersistenceSettingsStore: () => ({ settings: {} }) },
    "@/utils/error": {},
  });

  const view = harness.render(CertificateList);
  findElement(view, (element) => element.type === "Button" && element.props.icon?.type === "IconReload").props.onClick();
  await pendingRequest;
  assert.deepEqual(calls[0].slice(0, 2), [3, 7]);
  const keywordFilter = client.filter("(id={:keyword} || serialNumber={:keyword} || subjectName~{:keyword} || subjectAltNames~{:keyword})", {
    keyword: "example.com",
  });
  assert.equal(calls[0][2].filter, `deleted=null && ${keywordFilter} && validityNotAfter<=@now`);
  assert.ok(!calls[0][2].fields.split(",").includes("privateKey"));

  const table = findElement(harness.render(CertificateList), (element) => element.type === "Table").props;
  assert.deepEqual(table.dataSource, [imported, issued]);
  assert.equal(table.pagination.total, 16);
  const source = table.columns.find((column) => column.key === "source");
  assert.equal(
    findElement(source.render(null, imported), (element) => element.type === "Link"),
    undefined
  );
  assert.ok(findElement(source.render(null, issued), (element) => element.type === "Link"));
});

test("证书申请生成可运行任务，自动续期开关控制调度且保留域名引用", () => {
  let sequence = 0;
  const workflow = loadSource("../src/domain/workflow.ts", {
    "react-i18next": { getI18n: () => ({ t: (key) => key }) },
    nanoid: { nanoid: () => `request${++sequence}` },
  });
  const { newCertificateApplication } = loadSource("../src/domain/certificate-request.ts", { "./workflow": workflow });
  const config = {
    identifier: "domain",
    domains: "example.com;*.example.com",
    contactEmail: "admin@example.com",
    provider: "cloudflare",
    providerAccessId: "access",
    keySource: "auto",
    keyAlgorithm: "RSA2048",
    skipBeforeExpiryDays: 30,
    _assetRefs: { domains: [{ id: "domain", wildcard: true }] },
  };
  const scheduled = newCertificateApplication(config, true);
  assert.equal(scheduled.trigger, "scheduled");
  assert.equal(scheduled.triggerCron, "0 9 * * *");
  assert.equal(scheduled.enabled, true);
  assert.equal(scheduled.hasContent, true);
  assert.equal(scheduled.hasDraft, false);
  assert.deepEqual(
    scheduled.graphContent.nodes.map((node) => node.type),
    ["start", "bizApply", "end"]
  );
  assert.deepEqual(scheduled.graphContent.nodes[1].data.config, config);
  scheduled.graphDraft.nodes[1].data.config.domains = "draft.example.com";
  assert.equal(scheduled.graphContent.nodes[1].data.config.domains, "example.com;*.example.com");
  assert.equal(config.domains, "example.com;*.example.com");
  const manual = newCertificateApplication(config, false);
  assert.equal(manual.trigger, "manual");
  assert.equal(manual.triggerCron, "");
  assert.equal(manual.enabled, false);
  assert.deepEqual(manual.graphContent.nodes[0].data.config, { trigger: "manual" });
});

test("证书申请先登记再创建手动任务，启动失败重试复用原任务", async () => {
  const harness = hookHarness();
  const events = [],
    saved = [],
    started = [],
    navigated = [];
  let invalidForm = true,
    failStart = true,
    sequence = 0;
  const i18n = { t: (key) => key };
  const workflow = loadSource("../src/domain/workflow.ts", { "react-i18next": { getI18n: () => i18n }, nanoid: { nanoid: () => `node${++sequence}` } });
  const requests = loadSource("../src/domain/certificate-request.ts", { "./workflow": workflow });
  const form = {
    validateFields: async () => {
      events.push("validate");
      if (invalidForm) throw Error("missing fields");
    },
    getFieldsValue: () => ({
      identifier: "domain",
      domains: "example.test",
      contactEmail: "admin@example.test",
      challengeType: "dns-01",
      provider: "cloudflare",
      keySource: "auto",
      keyAlgorithm: "RSA2048",
      skipBeforeExpiryDays: 30,
    }),
  };
  const noop = () => undefined;
  const { default: WorkflowCertificateApplication } = loadSource("../src/pages/workflows/WorkflowCertificateApplication.tsx", {
    react: { ...harness.react, useMemo: (fn) => fn() },
    "react-i18next": { useTranslation: () => i18n },
    "react-router-dom": { useNavigate: () => (path) => navigated.push(path) },
    "@tabler/icons-react": { IconArrowLeft: noop },
    antd: {
      App: { useApp: () => ({ message: { warning: noop, success: noop }, notification: { error: noop } }) },
      Form: { useForm: () => [form] },
      Alert: "Alert",
      Button: "Button",
      Card: "Card",
      Space: "Space",
      Switch: "Switch",
    },
    "@/api/workflows": {
      startRun: async (id) => {
        events.push("run");
        started.push(id);
        if (failStart) throw Error("temporary failure");
      },
    },
    "@/components/workflow/designer/forms/BizApplyNodeConfigForm": noop,
    "@/domain/certificate-request": requests,
    "@/domain/provider": { CA_PROVIDERS: { LETSENCRYPT: "letsencrypt" } },
    "@/domain/workflow": workflow,
    "@/repository/workflow": {
      save: async (record) => {
        events.push("save");
        saved.push(record);
        return { ...record, id: "manual-request" };
      },
    },
    "@/repository/workflow-assets": {
      prepareWorkflowInputs: async (_, config) => {
        events.push("prepare");
        return { ...config, _assetRefs: { domains: [{ id: "registered-domain" }] } };
      },
    },
    "@/utils/error": { unwrapErrMsg: String },
    "@/utils/form": { applyTrimmedFormValues: () => events.push("trim") },
  });
  const render = () => harness.render(WorkflowCertificateApplication);
  const submit = async () => {
    findElement(render(), (e) => e.type === "Button" && e.props.type === "primary").props.onClick();
    await new Promise((resolve) => globalThis.setTimeout(resolve, 0));
  };
  findElement(render(), (e) => e.type === "Switch").props.onChange(false);
  await submit();
  assert.deepEqual(events, ["trim", "validate"]);
  assert.equal(saved.length, 0);
  invalidForm = false;
  events.length = 0;
  await submit();
  assert.deepEqual(events, ["trim", "validate", "prepare", "save", "run"]);
  assert.equal(saved.length, 1);
  assert.equal(saved[0].enabled, false);
  assert.equal(saved[0].trigger, "manual");
  assert.equal(saved[0].triggerCron, "");
  assert.equal(saved[0].graphContent.nodes[1].data.config._assetRefs.domains[0].id, "registered-domain");
  failStart = false;
  events.length = 0;
  await submit();
  assert.deepEqual(events, ["run"]);
  assert.equal(saved.length, 1);
  assert.deepEqual(started, ["manual-request", "manual-request"]);
  assert.deepEqual(navigated, ["/workflows/manual-request/runs"]);
});

test("登录验证码以请求体提交到原生认证接口，刷新挑战不复用取消键", async () => {
  const calls = [];
  const client = new PocketBase("http://127.0.0.1");
  client.beforeSend = (url, options) => ({
    url,
    options: {
      ...options,
      fetch: async (url, init) => {
        const path = new URL(url).pathname;
        calls.push({ path, body: JSON.parse(init.body), signal: init.signal });
        return new globalThis.Response(
          JSON.stringify(
            path.endsWith("login-captcha")
              ? { data: { required: true, id: "challenge", image: "data:image/png;base64,fixture", expiresIn: 120 } }
              : { token: "", record: { id: "test" } }
          ),
          { status: 200, headers: { "Content-Type": "application/json" } }
        );
      },
    },
  });
  const admin = loadSource("../src/repository/admin.ts", { "./_pocketbase": { COLLECTION_NAME_ADMIN: "_superusers", getPocketBase: () => client } });
  const challenge = await admin.getLoginCaptcha("admin@example.com");
  assert.equal(challenge.required, true);
  assert.deepEqual(calls[0], { path: "/api/security/login-captcha", body: { identity: "admin@example.com" }, signal: undefined });
  await admin.authWithPassword("admin@example.com", "password-fixture", { captchaId: challenge.id, captchaCode: "ABC234" });
  assert.equal(calls[1].path, "/api/collections/_superusers/auth-with-password");
  assert.deepEqual(calls[1].body, { identity: "admin@example.com", password: "password-fixture", captchaId: "challenge", captchaCode: "ABC234" });
  await admin.authWithPassword("admin@example.com", "password-fixture");
  assert.deepEqual(calls[2].body, { identity: "admin@example.com", password: "password-fixture" });
  await admin.authWithLoginOTP("otp-id", "123456", "mfa-id");
  assert.deepEqual(calls[3].body, { otpId: "otp-id", password: "123456", mfaId: "mfa-id" });
});

test("管理员令牌仅保存在会话存储，过期和退出时清除", () => {
  const values = new Map();
  const storage = { getItem: (key) => values.get(key) ?? null, setItem: (key, value) => values.set(key, value), removeItem: (key) => values.delete(key) };
  const oldValues = new Map([["pocketbase_auth", "old-persistent-token"]]);
  const persistent = { removeItem: (key) => oldValues.delete(key) };
  let expiration;
  const location = { hash: "", reload: () => undefined };
  const { getPocketBase } = loadSource(
    "../src/repository/_pocketbase.ts",
    {
      pocketbase: { __esModule: true, default: PocketBase, BaseAuthStore },
      "@/utils/url": { getBasePath: () => "http://127.0.0.1:5173" },
    },
    {
      sessionStorage: storage,
      localStorage: persistent,
      location,
      setInterval: (callback) => {
        expiration = callback;
      },
      window: { addEventListener: () => undefined },
    }
  );
  const pb = getPocketBase();
  assert.equal(oldValues.has("pocketbase_auth"), false);
  const token = `header.${Buffer.from(JSON.stringify({ exp: Math.floor(Date.now() / 1000) + 3600 })).toString("base64url")}.signature`;
  pb.authStore.save(token, { id: "operator", collectionName: "_superusers" });
  assert.equal(JSON.parse(values.get("opsnote_session")).token, token);
  assert.equal(oldValues.size, 0);
  pb.authStore.clear();
  assert.equal(values.has("opsnote_session"), false);
  pb.authStore.save(`header.${Buffer.from(JSON.stringify({ exp: 1 })).toString("base64url")}.signature`, { id: "operator" });
  expiration();
  assert.equal(values.has("opsnote_session"), false);
  assert.equal(location.hash, "/login");
});

function loadWorkflowTemplates(i18n) {
  let sequence = 0;
  const workflow = loadSource("../src/domain/workflow.ts", {
    "react-i18next": { getI18n: () => i18n },
    nanoid: { nanoid: () => `node${++sequence}` },
  });
  return loadSource("../src/domain/workflow-templates.ts", {
    "react-i18next": { getI18n: () => i18n },
    "./certificate": { CERTIFICATE_FORMATS: { PEM: "PEM" } },
    "./preset-templates": loadSource("../src/domain/preset-templates.ts"),
    "./provider": { DEPLOYMENT_PROVIDERS: { LOCAL: "local", SSH: "ssh" } },
    "./workflow": workflow,
  });
}

test("已有证书监测模板按天读取列表证书，条件和告警引用正确节点", () => {
  const i18n = { t: (key) => key };
  const { newImportedCertificateMonitor, newWorkflowFromTemplate } = loadWorkflowTemplates(i18n);
  const template = newImportedCertificateMonitor({ i18n });
  const [start, guard, end] = template.graphDraft.nodes;
  assert.deepEqual(start.data.config, { trigger: "scheduled", triggerCron: "0 9 * * *" });
  assert.equal(end.type, "end");
  assert.equal(template.hasDraft, true);
  assert.equal(template.hasContent, undefined);
  const [source, condition] = guard.blocks[0].blocks;
  assert.equal(source.type, "bizUpload");
  assert.deepEqual(source.data.config, { source: "record", certificate: "", privateKey: "", _assetRefs: {} });
  const [expired, expiring] = condition.blocks;
  assert.equal(expired.data.config.expression.left.selector.id, source.id);
  assert.equal(expired.data.config.expression.right.value, "false");
  assert.equal(expiring.data.config.expression.left.left.selector.id, source.id);
  assert.equal(expiring.data.config.expression.left.right.value, "true");
  assert.equal(expiring.data.config.expression.right.left.selector.name, "certificate.secondsLeft");
  assert.equal(expiring.data.config.expression.right.right.value, "2592000");
  const [, siteGuard] = newWorkflowFromTemplate("certtest", { i18n }).graphDraft.nodes;
  const [siteSource, siteCondition] = siteGuard.blocks[0].blocks;
  const siteExpiryCondition = siteCondition.blocks[0].data.config.expression.right;
  assert.equal(siteExpiryCondition.left.selector.id, siteSource.id);
  assert.equal(siteExpiryCondition.left.selector.name, "certificate.secondsLeft");
  assert.equal(siteExpiryCondition.right.value, "2592000");
  for (const notice of [expired.blocks[0], expiring.blocks[0], guard.blocks[1].blocks[0]]) {
    assert.equal(notice.type, "bizNotify");
    assert.ok(notice.data.config.subject);
    assert.ok(notice.data.config.message);
  }
  assert.notEqual(newImportedCertificateMonitor({ i18n }).graphDraft.nodes[0].id, start.id);
});

test("工作流发布等待自动保存并使用已校验的草稿快照", async () => {
  const oldGraph = { nodes: [{ type: "start", data: { name: "旧节点", config: { trigger: "manual" } } }] };
  const checkedGraph = { nodes: [{ type: "start", data: { name: "新节点", config: { trigger: "scheduled", triggerCron: "0 9 * * *" } } }] };
  const draftSave = Promise.withResolvers();
  let record = { id: "workflow", graphDraft: oldGraph, graphContent: oldGraph };
  const writes = [];
  const { useWorkflowStore } = loadSource("../src/stores/workflow/index.ts", {
    "@/domain/workflow": { WORKFLOW_NODE_TYPES: { START: "start" } },
    "@/repository/workflow": {
      get: async () => record,
      subscribe: async () => undefined,
      save: async (patch) => {
        writes.push(patch);
        if (writes.length === 1) await draftSave.promise;
        record = { ...record, ...patch };
        return record;
      },
    },
  });
  const store = useWorkflowStore.getState();
  await store.init(record.id);
  const saving = store.orchestrate(oldGraph);
  const publishing = store.publish(checkedGraph);
  await Promise.resolve();
  assert.equal(writes.length, 1);
  draftSave.resolve();
  await Promise.all([saving, publishing]);
  assert.equal(writes.length, 2);
  assert.equal(writes[1].graphDraft, checkedGraph);
  assert.equal(writes[1].graphContent, checkedGraph);
  assert.equal(writes[1].triggerCron, "0 9 * * *");
  assert.equal(writes[1].hasDraft, false);
  assert.deepEqual(useWorkflowStore.getState().workflow.graphContent, checkedGraph);
});

test("迟到的工作流请求和订阅保留当前工作流", async () => {
  const subscription = Promise.withResolvers();
  const oldLoad = Promise.withResolvers();
  const subscribed = Promise.withResolvers();
  const loading = Promise.withResolvers();
  let oldHandler;
  let oldSubscriptionClosed = false;
  const { useWorkflowStore } = loadSource("../src/stores/workflow/index.ts", {
    "@/domain/workflow": {},
    "@/repository/workflow": {
      get: async (id) => {
        if (id === "slow") {
          loading.resolve();
          return oldLoad.promise;
        }
        return { id };
      },
      subscribe: async (id, callback) => {
        if (id === "subscribing") {
          oldHandler = callback;
          subscribed.resolve();
          return subscription.promise;
        }
      },
    },
  });
  const store = useWorkflowStore.getState();
  const first = store.init("slow");
  await loading.promise;
  const second = store.init("subscribing");
  await subscribed.promise;
  await store.init("current");
  oldLoad.resolve({ id: "slow" });
  oldHandler({ record: { id: "subscribing", name: "旧请求" } });
  subscription.resolve(() => {
    oldSubscriptionClosed = true;
  });
  await Promise.all([first, second]);
  assert.equal(useWorkflowStore.getState().workflow.id, "current");
  assert.equal(oldSubscriptionClosed, true);
});

test("离开工作流时保存编辑快照，重新进入时读取已保存的草稿", async () => {
  const original = { nodes: [{ data: { name: "原名" } }] };
  const edited = { nodes: [{ data: { name: "新名" } }] };
  const records = new Map(["first", "second"].map((id) => [id, { id, graphContent: original, graphDraft: original }]));
  const deferredSave = Promise.withResolvers();
  const requests = [];
  const { useWorkflowStore } = loadSource("../src/stores/workflow/index.ts", {
    "@/domain/workflow": {},
    "@/repository/workflow": {
      get: async (id) => records.get(id),
      subscribe: async () => undefined,
      save: async (patch) => {
        requests.push(patch);
        await deferredSave.promise;
        const record = { ...records.get(patch.id), ...patch };
        records.set(patch.id, record);
        return record;
      },
    },
  });
  const store = useWorkflowStore.getState();
  await store.init("first");
  store.scheduleDraft(edited, assert.fail);
  assert.equal(useWorkflowStore.getState().workflow.graphDraft.nodes[0].data.name, "新名");
  edited.nodes[0].data.name = "后续变化";
  store.destroy();
  await store.init("second");
  assert.equal(requests.length, 1);
  assert.equal(requests[0].id, "first");
  assert.equal(requests[0].graphDraft.nodes[0].data.name, "新名");
  const returning = store.init("first");
  deferredSave.resolve();
  await returning;
  assert.equal(useWorkflowStore.getState().workflow.id, "first");
  assert.equal(useWorkflowStore.getState().workflow.graphDraft.nodes[0].data.name, "新名");
});

test("部署模板生成未启用的草稿，正确引用证书来源和部署结果", () => {
  const i18n = { t: (key) => key };
  const { CERTIFICATE_DEPLOYMENT_TEMPLATE_KEYS, newCertificateDeploymentWorkflow } = loadWorkflowTemplates(i18n);
  for (const key of CERTIFICATE_DEPLOYMENT_TEMPLATE_KEYS) {
    const template = newCertificateDeploymentWorkflow(key, { i18n });
    const [start, guard, end] = template.graphDraft.nodes;
    const [work, failure] = guard.blocks;
    const [source, deployment, check] = work.blocks;
    const [completed] = check.blocks;
    assert.equal(template.enabled, false);
    assert.equal(template.hasContent, false);
    assert.equal(template.hasDraft, true);
    assert.equal(end.type, "end");
    assert.equal(deployment.data.config.certificateOutputNodeId, source.id);
    assert.deepEqual(completed.data.config.expression, {
      type: "comparison",
      left: { type: "var", selector: { id: deployment.id, name: "node.skipped", type: "boolean" } },
      operator: "eq",
      right: { type: "const", value: "false", valueType: "boolean" },
    });
    assert.equal(completed.blocks[0].data.config.subject, "preset.builtin.notification.certificate_deployed.subject");
    assert.deepEqual(
      failure.blocks.map((node) => node.type),
      ["bizNotify", "end"]
    );
    assert.equal(failure.blocks[0].data.config.subject, "preset.builtin.notification.workflow_failed.subject");

    if (key === "existingdeploy") {
      assert.deepEqual(start.data.config, { trigger: "manual" });
      assert.equal(source.type, "bizUpload");
      assert.equal(source.data.config.source, "record");
      assert.equal(deployment.data.config.provider, undefined);
    } else {
      assert.deepEqual(start.data.config, { trigger: "scheduled", triggerCron: "0 9 * * *" });
      assert.equal(source.type, "bizApply");
      assert.equal(source.data.config.identifier, "domain");
      assert.equal(source.data.config.skipBeforeExpiryDays, 30);
      assert.equal(deployment.data.config.provider, key === "localnginx" ? "local" : "ssh");
      assert.equal(deployment.data.config.providerConfig.postCommand, "nginx -t && nginx -s reload");
      assert.equal(deployment.data.config.providerConfig.filePathForCrt, "");
      assert.equal(deployment.data.config.providerConfig.filePathForKey, "");
    }
  }
});

test("工作流选择器保留分页外的已选记录，查询只读取展示字段", async () => {
  const pb = new PocketBase();
  const queries = [];
  const repo = loadSource("../src/repository/workflow-assets.ts", {
    "@/api/_api": {},
    "@/repository/_pocketbase": {
      getPocketBase: () => ({
        filter: (...args) => pb.filter(...args),
        collection: (kind) => ({
          getList: async (page, perPage, options) => {
            queries.push({ kind, page, perPage, ...options });
            return { items: options.filter.includes("id =") ? [{ id: "selected", subjectName: "selected.example.com" }] : [{ id: "first" }] };
          },
        }),
      }),
    },
  });
  const keyword = 'x" || id != "';
  const records = await repo.catalogOptions("certificate", keyword, ["selected", "selected"]);
  assert.deepEqual(
    records.map((record) => record.id),
    ["selected", "first"]
  );
  assert.equal(queries.length, 2);
  assert.equal(queries[0].perPage, 50);
  assert.ok(queries[0].filter.includes(pb.filter("subjectName ~ {:keyword}", { keyword })));
  assert.ok(queries.every((query) => query.filter.includes("deleted = null")));
  assert.ok(queries.every((query) => !query.fields.split(",").some((field) => ["certificate", "privateKey", "config"].includes(field))));
  assert.equal(queries[1].filter.match(/id =/g).length, 1);
});

test("手动修改工作流字段解除对应引用，节点保存调用登记接口", async () => {
  const requests = [];
  const repo = loadSource("../src/repository/workflow-assets.ts", {
    "@/api/_api": {
      post: async (request) => {
        requests.push(request);
        return { data: { source: "record", _assetRefs: { certificateId: "saved" } } };
      },
    },
    "@/repository/_pocketbase": {},
  });
  const refs = { domains: [{ id: "domain" }], domainId: "sni", serverId: "server", certificateId: "certificate" };
  assert.deepEqual(repo.clearEditedAssetRefs({ domain: "new.example.com" }, refs), { domains: refs.domains, serverId: "server", certificateId: "certificate" });
  assert.deepEqual(repo.clearEditedAssetRefs({ host: "192.0.2.1", certificate: "changed" }, refs), { domains: refs.domains, domainId: "sni" });
  assert.deepEqual(repo.clearEditedAssetRefs({ host: "192.0.2.1" }, { domainId: "sni", followDomainServer: true }), { domainId: "sni" });
  assert.deepEqual(repo.clearEditedAssetRefs({ domain: "new.example.com" }, { domainId: "sni", followDomainServer: true }), {});
  assert.equal(refs.serverId, "server");
  const ignored = { message: "unchanged" };
  assert.equal(await repo.prepareWorkflowInputs("bizNotify", ignored), ignored);
  assert.equal(requests.length, 0);
  const prepared = await repo.prepareWorkflowInputs("bizUpload", { source: "form" });
  assert.equal(prepared._assetRefs.certificateId, "saved");
  assert.deepEqual(requests[0], { url: "/api/assets/workflow-inputs", body: { nodeType: "bizUpload", config: { source: "form" } } });
});

test("工作流保留手填域名，新增已关联服务器的监控域名后跟随其归属", () => {
  const { default: WorkflowAssetFields } = loadSource("../src/components/assets/WorkflowAssetFields.tsx", {
    react: { useState: () => ["domain", () => {}] },
    ahooks: {},
    antd: { Button: "Button", Form: { Item: "FormItem" }, Select: "Select", Space: { Compact: "Compact" } },
    "@/components/certificate/CertificateImportModal": {},
    "@/pages/domains/DomainList": { DomainForm: "DomainForm" },
    "@/pages/servers/ServerList": { ServerForm: "ServerForm" },
    "@/repository/workflow-assets": {},
  });
  const domain = {
    id: "added",
    domain: "added.example.test",
    serverRef: "new",
    expand: { serverRef: { id: "new", host: "192.0.2.2" } },
  };
  const enterDomain = (kind, initialFields, initialRefs) => {
    const fields = { ...initialFields };
    let refs = initialRefs;
    const form = {
      getFieldValue: (name) => fields[name],
      setFieldValue: (name, value) => {
        fields[name] = value;
      },
    };
    const controls = WorkflowAssetFields({ form, kind }).props.children;
    const view = controls.type({
      ...controls.props,
      value: refs,
      onChange: (next) => {
        refs = next;
      },
    });
    findElement(view, (element) => element.type === "DomainForm").props.onSuccess(domain);
    return { fields, refs };
  };
  const mixed = enterDomain("apply", { domains: "typed.example.test" }, {});
  assert.equal(mixed.fields.domains, "typed.example.test;added.example.test");
  assert.equal(mixed.refs.domains, undefined);

  const selected = enterDomain("apply", { domains: "selected.example.test" }, { domains: [{ id: "selected" }] });
  assert.deepEqual(selected.refs.domains, [{ id: "selected" }, { id: "added" }]);

  const monitor = enterDomain("monitor", { host: "192.0.2.1" }, { serverId: "old" });
  assert.deepEqual(monitor.fields, { host: "192.0.2.2", domain: "added.example.test" });
  assert.deepEqual(monitor.refs, { domainId: "added", followDomainServer: true, serverId: undefined });
});

test("网址密码保留首尾空格，普通字段继续裁剪", () => {
  assert.deepEqual(trimFormValues({ name: " site ", loginPassword: "  secret  ", password: "  secret  " }), {
    name: "site",
    loginPassword: "  secret  ",
    password: "  secret  ",
  });
});

test("到期判断覆盖前后一天内及精确到期边界", (t) => {
  const now = Date.parse("2026-11-11T12:00:00Z");
  t.mock.method(Date, "now", () => now);
  for (const elapsed of [1, 12 * 3600000, 86400000]) {
    const date = new Date(now - elapsed).toISOString();
    assert.equal(asset.isExpired(date), true);
    assert.equal(asset.isExpiringSoon(date), false);
    assert.deepEqual(asset.expiryBadge(date), { color: "red", text: "已过期 1 天" });
  }
  const future = new Date(now + 1).toISOString();
  assert.equal(asset.daysLeft(future), 1);
  assert.equal(asset.isExpired(future), false);
  assert.equal(asset.isExpiringSoon(future), true);
  assert.equal(asset.daysLeft(new Date(now).toISOString()), 0);
  for (const date of [undefined, "", "invalid"]) {
    assert.equal(asset.daysLeft(date), undefined);
    assert.equal(asset.isExpired(date), false);
    assert.equal(asset.isExpiringSoon(date), false);
  }
});

function findElement(element, predicate) {
  if (Array.isArray(element)) {
    for (const child of element) {
      const found = findElement(child, predicate);
      if (found) return found;
    }
  } else if (element && typeof element === "object") {
    if (predicate(element)) return element;
    return findElement(element.props?.children, predicate);
  }
}

function hookHarness() {
  const slots = [];
  let cursor = 0;
  let effects = [];
  const same = (a, b) => a && a.length === b.length && a.every((value, index) => Object.is(value, b[index]));
  const react = {
    useState(initial) {
      const index = cursor++;
      if (!(index in slots)) slots[index] = typeof initial === "function" ? initial() : initial;
      return [
        slots[index],
        (value) => {
          slots[index] = typeof value === "function" ? value(slots[index]) : value;
        },
      ];
    },
    useRef(initial) {
      const index = cursor++;
      if (!(index in slots)) slots[index] = { current: initial };
      return slots[index];
    },
    useCallback(callback, deps) {
      const index = cursor++;
      if (!same(slots[index]?.deps, deps)) slots[index] = { deps, callback };
      return slots[index].callback;
    },
    useEffect(callback, deps) {
      const index = cursor++;
      if (!same(slots[index]?.deps, deps)) {
        const previous = slots[index];
        slots[index] = { deps, effect: true };
        effects.push(() => {
          previous?.cleanup?.();
          slots[index].cleanup = callback();
        });
      }
    },
  };
  return {
    react,
    render(fn) {
      cursor = 0;
      effects = [];
      const result = fn();
      effects.forEach((effect) => effect());
      return result;
    },
    dispose() {
      slots.forEach((slot) => {
        if (slot?.effect) slot.cleanup?.();
      });
    },
  };
}

function passwordEnvironment() {
  const listeners = new Map();
  const target = (prefix) => ({
    addEventListener(name, listener) {
      listeners.set(`${prefix}.${name}`, listener);
    },
    removeEventListener(name) {
      listeners.delete(`${prefix}.${name}`);
    },
  });
  const timers = new Map();
  let next = 0;
  return {
    window: { ...target("window"), isSecureContext: true },
    document: { ...target("document"), hidden: false },
    setTimeout(fn) {
      const id = ++next;
      timers.set(id, fn);
      return id;
    },
    clearTimeout(id) {
      timers.delete(id);
    },
    emit(name) {
      listeners.get(name)?.();
    },
    expire() {
      const callbacks = [...timers.values()];
      timers.clear();
      callbacks.forEach((fn) => fn());
    },
  };
}

test("明文密码按版本失效，并在超时、失焦和切换标签时清理", async (t) => {
  const harness = hookHarness();
  t.after(harness.dispose);
  const browser = passwordEnvironment();
  const { default: usePasswords, PASSWORD_VISIBLE_MS } = loadSource("../src/hooks/useRevealedPasswords.ts", { react: harness.react }, browser);
  let now = 1000;
  t.mock.method(Date, "now", () => now);
  const render = () => harness.render(usePasswords);
  const record = { id: "site", updated: "v1" };
  await render().show(record, async () => "secret");
  assert.equal(render().get(record), "secret");
  assert.equal(render().get({ ...record, updated: "v2" }), undefined);
  now += PASSWORD_VISIBLE_MS + 1;
  browser.expire();
  assert.equal(render().get(record), undefined);
  await render().show(record, async () => "secret");
  browser.emit("window.blur");
  assert.equal(render().get(record), undefined);
  await render().show(record, async () => "secret");
  browser.document.hidden = true;
  browser.emit("document.visibilitychange");
  assert.equal(render().get(record), undefined);
  browser.document.hidden = false;
  let resolve;
  const pending = render().show(
    record,
    () =>
      new Promise((done) => {
        resolve = done;
      })
  );
  browser.emit("window.blur");
  resolve("late response");
  await pending;
  assert.equal(render().get(record), undefined);
});

test("台账筛选安全转义输入，并包含日期与关联条件", () => {
  const { assetFilter } = loadSource("../src/utils/asset-query.ts");
  const pb = new PocketBase();
  const escape = (expression, params) => pb.filter(expression, params);
  const keyword = "x' || name != ''";
  const filter = assetFilter("servers", { page: 1, keyword, state: "expiringSoon", group: "生产" }, escape, new Date("2026-11-11T00:00:00Z"));
  assert.ok(filter.includes(pb.filter("name ~ {:keyword}", { keyword })));
  assert.ok(filter.includes("2026-11-11 00:00:00.000Z"));
  assert.ok(filter.includes("2026-12-11 00:00:00.000Z"));
  assert.ok(filter.includes('groupName = "生产"'));
  for (const collection of ["domains", "servers"]) {
    const now = new Date("2026-11-11T00:00:00Z");
    const custom = assetFilter(collection, { page: 1, state: "expiringSoon", warningDays: 45 }, escape, now);
    assert.ok(custom.includes("2026-12-26 00:00:00.000Z"));
    const shortWindow = assetFilter(collection, { page: 1, state: "expiringSoon", warningDays: 10 }, escape, now);
    assert.ok(shortWindow.includes("2026-11-21 00:00:00.000Z"));
  }
  const sites = assetFilter("websites", { page: 1, state: "withCredential", serverId: "server" }, escape);
  assert.ok(sites.includes('loginPassword != ""'));
  assert.ok(sites.includes('serverRef = "server"'));
});

test("列表按页查询，服务器选择仅请求必要字段", async () => {
  const calls = [];
  const real = new PocketBase();
  const pb = {
    filter: (...args) => real.filter(...args),
    collection(name) {
      return {
        getList: async (...args) => {
          calls.push({ name, args });
          return { items: [] };
        },
      };
    },
  };
  const repository = loadSource("../src/repository/asset.ts", {
    "@/api/_api": {},
    "@/repository/_pocketbase": { getPocketBase: () => pb },
    "@/utils/asset-query": loadSource("../src/utils/asset-query.ts"),
  });
  await repository.listServers({ page: 3, keyword: "web" });
  await repository.listWebsites({ page: 2 });
  await repository.listServerOptions("host");
  assert.deepEqual(
    calls.map((call) => call.args.slice(0, 2)),
    [
      [3, 15],
      [2, 15],
      [1, 50],
    ]
  );
  assert.equal(calls[2].args[2].fields, "id,name,host");
  assert.equal(calls[1].args[2].expand, "serverRef");
});

test("域名分页批量关联 SSL，保存仅发送域名登记字段", async () => {
  const calls = [];
  const pb = new PocketBase();
  const repository = loadSource("../src/repository/asset.ts", {
    "@/api/_api": {
      get: async ({ url }) => {
        calls.push(url);
        return { data: { d1: { id: "cert1", status: "valid" } } };
      },
    },
    "@/repository/_pocketbase": {
      getPocketBase: () => ({
        filter: (...args) => pb.filter(...args),
        collection: (name) => ({
          getList: async (...args) => {
            calls.push({ name, args });
            return {
              items: [
                { id: "d1", domain: "example.com" },
                { id: "d2", domain: "missing.com" },
              ],
              totalItems: 17,
              totalPages: 2,
            };
          },
          create: async (payload, options) => {
            calls.push({ name, payload, options });
            return payload;
          },
        }),
      }),
    },
    "@/utils/asset-query": loadSource("../src/utils/asset-query.ts"),
  });
  const result = await repository.listDomains({ page: 2, state: "unbound" });
  assert.equal(result.items[0].ssl.id, "cert1");
  assert.equal(result.items[1].ssl, null);
  assert.deepEqual(calls[0].args.slice(0, 2), [2, 15]);
  assert.equal(calls[0].name, "domains");
  assert.equal(calls[0].args[2].expand, "serverRef");
  assert.ok(calls[0].args[2].filter.includes('serverRef = ""'));
  assert.equal(calls[1], "/api/assets/domain-certificates?ids=d1%2Cd2");
  await repository.createDomain({
    domain: " example.com ",
    serverRef: "srv",
    registeredAt: "",
    expiresAt: "",
    name: "unused",
    loginUsername: "unused",
    loginPassword: "unused",
    ssl: { id: "unused" },
  });
  assert.deepEqual(calls[2].payload, { domain: "example.com", serverRef: "srv", registeredAt: "", expiresAt: "", autoLookup: true, tags: [], remark: "" });
  assert.equal(calls[2].options.expand, "serverRef");
});

test("域名列表展示登记和证书信息，编辑单一表单，搜索重置页码", async (t) => {
  const harness = hookHarness();
  t.after(harness.dispose);
  const stub = () => null;
  let lastQuery;
  let refreshes = 0;
  let saved;
  const record = {
    id: "domain1",
    domain: "example.com",
    autoLookup: true,
    serverRef: "srv",
    expand: { serverRef: { id: "srv", name: "server", host: "192.0.2.1" } },
    ssl: { id: "cert1", status: "valid" },
  };
  const antd = Object.fromEntries(
    ["Button", "DatePicker", "Segmented", "Select", "Skeleton", "Space", "Switch", "Table", "Tag", "Tooltip"].map((name) => [name, name])
  );
  Object.assign(antd, {
    App: { useApp: () => ({ modal: {}, notification: { error: stub, warning: stub, success: stub } }) },
    Input: Object.assign(() => null, { Search: "Search", TextArea: "TextArea" }),
    Form: Object.assign(stub, { useForm: () => [{}], useWatch: () => true, Item: "FormItem" }),
    Typography: { Text: "Text" },
  });
  const ModalForm = () => null;
  const { default: DomainList } = loadSource("../src/pages/domains/DomainList.tsx", {
    react: { ...harness.react, lazy: () => stub, Suspense: "Suspense" },
    "react-router-dom": { Link: "Link", useSearchParams: () => [new URLSearchParams("keyword=dashboard.example.test")] },
    ahooks: { useMount: stub, useRequest: (fn) => ({ data: fn(), loading: false, refresh: () => refreshes++ }) },
    antd,
    "@tabler/icons-react": new Proxy({}, { get: () => stub }),
    "@/components/Empty": stub,
    "@/components/ModalForm": ModalForm,
    "@/components/ServerSelect": stub,
    "@/domain/asset": asset,
    "@/stores/settings": { usePersistenceSettingsStore: (selector) => selector({ settings: { assetsWarningDaysBeforeExpire: 45 }, loadSettings: stub }) },
    "@/repository/asset": {
      listDomains: (query) => {
        lastQuery = query;
        return { items: [record], totalItems: 31, totalPages: 3 };
      },
      updateDomain: async (id, values) => {
        saved = { id, values };
      },
    },
    "@/utils/error": { unwrapErrMsg: String },
  });
  const render = () => harness.render(DomainList);
  const table = () => findElement(render(), (el) => el.type === "Table").props;
  render();
  assert.equal(lastQuery.keyword, "dashboard.example.test");
  assert.equal(lastQuery.warningDays, 45);
  assert.deepEqual(
    table().columns.map((col) => col.key),
    ["domain", "serverRef", "registeredAt", "expiresAt", "ssl", "actions"]
  );
  const serverCell = table()
    .columns.find((col) => col.key === "serverRef")
    .render(null, record);
  assert.equal(findElement(serverCell, (el) => el.type === "Link").props.to, "/servers?keyword=192.0.2.1");
  assert.equal(
    findElement(render(), (el) => el.type?.name === "DomainForm"),
    undefined
  );
  const actions = table()
    .columns.find((col) => col.key === "actions")
    .render(null, record);
  findElement(actions, (el) => el.type === "Button" && el.props["aria-label"] === "编辑域名").props.onClick();
  const editor = findElement(render(), (el) => el.type?.name === "DomainForm");
  const formTree = harness.render(() => editor.type(editor.props));
  const fields = [];
  const collectFields = (element) => {
    if (Array.isArray(element)) return element.forEach(collectFields);
    if (element?.props) {
      if (element.type === "FormItem" && element.props.name) fields.push(element.props.name);
      collectFields(element.props.children);
    }
  };
  collectFields(formTree);
  assert.deepEqual(fields, ["domain", "serverRef", "autoLookup", "registeredAt", "expiresAt", "tags", "remark"]);
  assert.equal(findElement(formTree, (el) => el.type === "DatePicker").props.disabled, true);
  await formTree.props.onFinish({
    domain: " example.com ",
    serverRef: "srv",
    registeredAt: { toISOString: () => "2026-01-01T00:00:00.000Z" },
    expiresAt: undefined,
  });
  assert.equal(saved.id, record.id);
  assert.equal(saved.values.domain, "example.com");
  assert.equal(saved.values.registeredAt, "2026-01-01T00:00:00.000Z");
  assert.equal(saved.values.expiresAt, "");
  assert.equal(saved.values.autoLookup, true);
  assert.equal(refreshes, 1);
  assert.equal(
    findElement(render(), (el) => el.type?.name === "DomainForm"),
    undefined
  );
  table().onChange({ current: 2 }, {}, {});
  table();
  assert.equal(lastQuery.page, 2);
  findElement(render(), (el) => el.type === "Search").props.onSearch("example");
  table();
  assert.equal(lastQuery.page, 1);
  assert.equal(lastQuery.keyword, "example");
  const { assetFilter } = loadSource("../src/utils/asset-query.ts");
  const pb = new PocketBase();
  const filter = assetFilter("domains", { page: 1, keyword: "x\" || id != ''", state: "expired", serverId: "srv" }, (...args) => pb.filter(...args));
  assert.ok(filter.includes("expiresAt <"));
  assert.ok(filter.includes("serverRef.host ~"));
  assert.ok(!filter.includes("loginUsername"));
});
