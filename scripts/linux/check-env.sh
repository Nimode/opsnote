#!/usr/bin/env bash
# 只读检查运行环境；参数为程序路径和数据目录。
set -u
export LC_ALL=C
binary=${1:-/opt/opsnote/opsnote}
data_dir=${2:-/var/lib/opsnote}
failures=0
warnings=0
pass() { printf '[PASS] %s\n' "$*"; }
info() { printf '[INFO] %s\n' "$*"; }
fail() { printf '[FAIL] %s\n' "$*"; failures=$((failures + 1)); }
warn() { printf '[WARN] %s\n' "$*"; warnings=$((warnings + 1)); }

info "OS: $(uname -sr); architecture: $(uname -m); user: $(id -un)"
if [ -r /etc/centos-release ]; then cat /etc/centos-release; fi
kernel=$(uname -r)
if awk -v version="$kernel" 'BEGIN {split(version,p,"."); exit !(p[1]>3 || (p[1]==3 && p[2]>=2))}'; then
  pass "Linux kernel >= 3.2"
else
  fail "Go 1.26 requires Linux kernel >= 3.2"
fi
case "$(uname -m)" in
  x86_64) info "Use the linux-amd64 / GOAMD64=v1 binary" ;;
  aarch64) info "Use the linux-arm64 binary" ;;
  *) warn "Verify binary support for this CPU architecture" ;;
esac

if [ -x "$binary" ]; then
  if "$binary" version; then pass "Executable starts"; else fail "Executable cannot start; check CPU, kernel and permissions"; fi
  if [ -f "$data_dir/.opsnote-security.json" ]; then
    if "$binary" security-info >/dev/null 2>&1; then pass "Executable supports encrypted data"; else fail "Encrypted data requires a security-capable executable"; fi
  fi
  if command -v file >/dev/null 2>&1; then file "$binary"; fi
else
  fail "Executable missing or not executable: $binary"
fi

if [ -d "$data_dir" ]; then
  if [ -r "$data_dir" ] && [ -w "$data_dir" ] && [ -x "$data_dir" ]; then pass "Data directory accessible to current user"; else fail "Current user cannot read/write data directory: $data_dir"; fi
  if [ "$(id -u)" = 0 ] && id opsnote >/dev/null 2>&1 && command -v runuser >/dev/null 2>&1; then
    if runuser -u opsnote -- test -w "$data_dir"; then pass "opsnote service user can write data directory"; else fail "opsnote service user cannot write data directory"; fi
    for database in "$data_dir/data.db" "$data_dir/auxiliary.db"; do
      if [ -f "$database" ]; then
        if runuser -u opsnote -- test -r "$database" && runuser -u opsnote -- test -w "$database"; then pass "Service user can read/write: $database"; else fail "Database ownership/permissions incorrect: $database"; fi
      fi
    done
    if [ -f "$data_dir/.secret" ] && ! runuser -u opsnote -- test -r "$data_dir/.secret"; then fail "Service user cannot read .secret"; fi
  fi
  df -h "$data_dir"
  available=$(df -Pk "$data_dir" | awk 'NR==2 {print $4}')
  if [ "${available:-0}" -lt 1048576 ]; then warn "Less than 1 GiB free; review database and backup space"; fi
else
  fail "Data directory missing: $data_dir"
fi

if [ -n "${OPSNOTE_MASTER_KEY_FILE:-}" ]; then
  key_file=$OPSNOTE_MASTER_KEY_FILE
  if [ -f "$key_file" ]; then
    if [ -r "$key_file" ] && [ "$(wc -c < "$key_file")" -eq 32 ]; then pass "Master key readable and 32 bytes"; else fail "Master key missing read permission or invalid length"; fi
  elif [ -f "$data_dir/.opsnote-security.json" ]; then
    fail "Encrypted data requires the original master key: $key_file"
  elif [ -d "$(dirname "$key_file")" ] && [ -w "$(dirname "$key_file")" ]; then
    pass "Master key directory writable for first initialization"
  else
    fail "Create a dedicated writable master key directory: $(dirname "$key_file")"
  fi
else
  info "Set OPSNOTE_MASTER_KEY_FILE when checking a service using a configured master key"
fi

ca_bundle=${SSL_CERT_FILE:-}
if [ -z "$ca_bundle" ]; then
  for candidate in /etc/pki/tls/certs/ca-bundle.crt /etc/ssl/certs/ca-certificates.crt; do
    if [ -s "$candidate" ]; then ca_bundle=$candidate; break; fi
  done
fi
if [ -n "$ca_bundle" ] && [ -s "$ca_bundle" ]; then pass "CA certificates: $ca_bundle"; else fail "No CA certificate bundle; install/update ca-certificates"; fi
info "System time: $(date '+%F %T %Z'); service defaults to TZ=Asia/Shanghai"

if command -v systemctl >/dev/null 2>&1; then
  systemctl --version | head -n 1
  if [ -d /run/systemd/system ]; then pass "systemd is running"; else warn "systemd is not PID 1; use a container restart policy or another supervisor"; fi
else
  warn "systemctl not installed; the binary can run but needs a process supervisor"
fi
if command -v ss >/dev/null 2>&1; then
  info "Current listeners on port 8090:"
  ss -lnt | awk 'NR==1 || $4 ~ /:8090$/'
fi

if command -v getent >/dev/null 2>&1; then
  if getent ahosts data.iana.org >/dev/null 2>&1; then pass "DNS resolution"; else fail "Cannot resolve data.iana.org"; fi
fi
if command -v curl >/dev/null 2>&1; then
  for endpoint in https://data.iana.org/rdap/dns.json https://www.iana.org/domains/root/db/cn.html https://rdap.verisign.com/com/v1/domain/example.com; do
    if curl --noproxy '*' --fail --silent --show-error --location --connect-timeout 5 --max-time 15 --output /dev/null "$endpoint"; then pass "HTTPS: $endpoint"; else fail "Direct HTTPS lookup unavailable: $endpoint"; fi
  done
else
  warn "curl not installed; HTTPS checks skipped (curl is a diagnostic tool, not an application dependency)"
fi
if command -v timeout >/dev/null 2>&1; then
  if timeout 8 bash -c 'exec 3<>/dev/tcp/whois.cnnic.cn/43; printf "baidu.cn\r\n" >&3; IFS= read -r line <&3; test -n "$line"' >/dev/null 2>&1; then
    pass "WHOIS TCP 43"
  else
    warn "WHOIS TCP 43 unavailable; RDAP can still work but WHOIS fallback will fail"
  fi
fi

printf '\nResult: %s failure(s), %s warning(s)\n' "$failures" "$warnings"
[ "$failures" -eq 0 ]
