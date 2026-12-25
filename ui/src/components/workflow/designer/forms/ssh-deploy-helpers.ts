import { initPresetScript as _initPresetScript } from "./local-deploy-helpers";
export const initPresetScript = (
  key: Parameters<typeof _initPresetScript>[0] | "sh_replace_synologydsm_ssl" | "sh_replace_fnos_ssl" | "sh_replace_qnap_ssl",
  params?: Parameters<typeof _initPresetScript>[1]
) => {
  switch (key) {
    case "sh_replace_synologydsm_ssl":
      return `# *** 需要 root 权限 ***
# 注意仅支持替换证书，需本身已开启过一次 HTTPS
# 脚本参考 https://github.com/catchdave/ssl-certs/blob/main/replace_synology_ssl_certs.sh
set -u

# 请将以下变量替换为实际值
tmpFullchainPath="\${CERTIMATE_DEPLOYER_CMDVAR_CERTIFICATE_PATH}" # 证书文件路径（与表单中保持一致）
tmpCertPath="\${CERTIMATE_DEPLOYER_CMDVAR_CERTIFICATE_SERVER_PATH}" # 服务器证书文件路径（与表单中保持一致）
tmpKeyPath="\${CERTIMATE_DEPLOYER_CMDVAR_PRIVATEKEY_PATH}" # 私钥文件路径（与表单中保持一致）

DEBUG=1
error_exit() { echo "[ERROR] $1"; exit 1; }
warn() { echo "[WARN] $1"; }
info() { echo "[INFO] $1"; }
debug() { [[ "\${DEBUG}" ]] && echo "[DEBUG] $1"; }

certs_src_dir="/usr/syno/etc/certificate/system/default"
target_cert_dirs=(
  "/usr/syno/etc/certificate/system/FQDN"
  "/usr/local/etc/certificate/ScsiTarget/pkg-scsi-plugin-server/"
  "/usr/local/etc/certificate/SynologyDrive/SynologyDrive/"
  "/usr/local/etc/certificate/WebDAVServer/webdav/"
  "/usr/local/etc/certificate/ActiveBackup/ActiveBackup/"
  "/usr/syno/etc/certificate/smbftpd/ftpd/")

# 获取证书目录
default_dir_name=$(</usr/syno/etc/certificate/_archive/DEFAULT)
if [[ -n "$default_dir_name" ]]; then
  target_cert_dirs+=("/usr/syno/etc/certificate/_archive/\${default_dir_name}")
  debug "Default cert directory found: '/usr/syno/etc/certificate/_archive/\${default_dir_name}'"
else
  warn "No default directory found. Probably unusual? Check: 'cat /usr/syno/etc/certificate/_archive/DEFAULT'"
fi

# 获取反向代理证书目录
for proxy in /usr/syno/etc/certificate/ReverseProxy/*/; do
  debug "Found proxy dir: \${proxy}"
  target_cert_dirs+=("\${proxy}")
done

[[ "\${DEBUG}" ]] && set -x

# 复制文件
cp -rf "$tmpFullchainPath" "\${certs_src_dir}/fullchain.pem" || error_exit "Halting because of error moving fullchain file"
cp -rf "$tmpCertPath" "\${certs_src_dir}/cert.pem" || error_exit "Halting because of error moving cert file"
cp -rf "$tmpKeyPath" "\${certs_src_dir}/privkey.pem" || error_exit "Halting because of error moving privkey file"
chown root:root "\${certs_src_dir}/"{privkey,fullchain,cert}.pem || error_exit "Halting because of error chowning files"
info "Certs moved from /tmp & chowned."

# 替换证书
for target_dir in "\${target_cert_dirs[@]}"; do
  if [[ ! -d "$target_dir" ]]; then
    debug "Target cert directory '$target_dir' not found, skipping..."
    continue
  fi
  info "Copying certificates to '$target_dir'"
  # 保留目标目录中已有文件的属主/属组/权限位：
  # 这些目录的属组由 DSM 按套件的运行用户设置（如 ActiveBackup、SynologyDrive），
  # 在此强制 chown root:root 会使套件无法读取 privkey.pem，导致 TLS 握手失败
  # （例如 Active Backup for Business 报 "Convert to ssl channel failed: -2"）。
  for name in privkey fullchain cert; do
    src="\${certs_src_dir}/\${name}.pem"
    dst="$target_dir/\${name}.pem"
    if [[ -f "$dst" ]]; then
      owner=$(stat -c '%U:%G' "$dst" 2>/dev/null)
      mode=$(stat -c '%a' "$dst" 2>/dev/null)
      if cp "$src" "$dst" 2>/dev/null; then
        [[ -n "$owner" ]] && chown "$owner" "$dst" 2>/dev/null
        [[ -n "$mode" ]] && chmod "$mode" "$dst" 2>/dev/null
      else
        warn "Error copying $src to $dst"
      fi
    elif cp "$src" "$dst" 2>/dev/null; then
      # 文件不存在（如该套件尚未启用过 HTTPS）：按 DSM 惯例以 root:root 400 创建
      chmod 400 "$dst" 2>/dev/null
    else
      warn "Error creating $dst"
    fi
  done
done

# 重启服务
info "Rebooting all the things..."
/usr/syno/bin/synosystemctl restart nmbd
/usr/syno/bin/synosystemctl restart avahi
/usr/syno/bin/synosystemctl restart ldap-server
/usr/syno/bin/synopkg is_onoff ScsiTarget 1>/dev/null && /usr/syno/bin/synopkg restart ScsiTarget
/usr/syno/bin/synopkg is_onoff SynologyDrive 1>/dev/null && /usr/syno/bin/synopkg restart SynologyDrive
/usr/syno/bin/synopkg is_onoff WebDAVServer 1>/dev/null && /usr/syno/bin/synopkg restart WebDAVServer
/usr/syno/bin/synopkg is_onoff ActiveBackup 1>/dev/null && /usr/syno/bin/synopkg restart ActiveBackup
if ! /usr/syno/bin/synow3tool --gen-all && sudo /usr/syno/bin/synosystemctl restart nginx; then
  warn "nginx failed to restart"
fi

info "Completed"
      `.trim();

    case "sh_replace_fnos_ssl":
      return `# 使用 root 运行，需先在飞牛面板启用 HTTPS。
set -eu
umask 077
tmpFullchainPath="\${CERTIMATE_DEPLOYER_CMDVAR_CERTIFICATE_PATH}"
tmpKeyPath="\${CERTIMATE_DEPLOYER_CMDVAR_PRIVATEKEY_PATH}"

# 多张证书时，请根据 /usr/trim/etc/network_cert_all.conf 同时填写证书和私钥路径。
fnCertPath=""
fnKeyPath=""
fnFullchainPath=""

if [ -z "$fnCertPath" ] && [ -z "$fnKeyPath" ]; then
  certConf="/usr/trim/etc/network_gateway_cert.conf"
  [ -r "$certConf" ] || { echo "无法读取飞牛 HTTPS 配置"; exit 1; }
  entries=$(tr -d '\\r\\n' < "$certConf" | tr '}' '\\n' | grep '"cert"[[:space:]]*:' | grep -v '"fallback"' || true)
  [ "$(printf '%s\\n' "$entries" | grep -c '"cert"')" -eq 1 ] || { echo "无法确定唯一证书，请手动指定目标路径"; exit 1; }
  fnCertPath=$(printf '%s' "$entries" | sed -n 's/.*"cert"[[:space:]]*:[[:space:]]*"\\([^"]*\\)".*/\\1/p')
  fnKeyPath=$(printf '%s' "$entries" | sed -n 's/.*"key"[[:space:]]*:[[:space:]]*"\\([^"]*\\)".*/\\1/p')
fi
[ -f "$fnCertPath" ] && [ -f "$fnKeyPath" ] || { echo "目标证书或私钥不存在"; exit 1; }
[ -n "$fnFullchainPath" ] || fnFullchainPath="$(dirname "$fnCertPath")/fullchain.crt"
[ "$fnKeyPath" != "$fnCertPath" ] && [ "$fnKeyPath" != "$fnFullchainPath" ] || { echo "私钥路径与证书重复"; exit 1; }

# 先核对实际写入的完整链和私钥，校验失败时保留原文件。
certPub=$(openssl x509 -in "$tmpFullchainPath" -noout -pubkey)
keyPub=$(openssl pkey -in "$tmpKeyPath" -passin pass: -pubout)
[ -n "$certPub" ] && [ "$certPub" = "$keyPub" ] || { echo "证书与私钥不匹配"; exit 1; }
startDate=$(openssl x509 -startdate -noout -in "$tmpFullchainPath")
endDate=$(openssl x509 -enddate -noout -in "$tmpFullchainPath")
startMs=$(date -d "$(printf '%s' "$startDate" | cut -d= -f2-)" +%s%3N)
endMs=$(date -d "$(printf '%s' "$endDate" | cut -d= -f2-)" +%s%3N)

install -o root -g www-data -m 0640 -- "$tmpKeyPath" "$fnKeyPath"
install -o root -g www-data -m 0644 -- "$tmpFullchainPath" "$fnCertPath"
if [ "$fnFullchainPath" != "$fnCertPath" ]; then
  install -o root -g www-data -m 0644 -- "$tmpFullchainPath" "$fnFullchainPath"
fi
echo "UPDATE cert SET valid_from=:start_ms, valid_to=:end_ms WHERE certificate=:'cert_path'" | psql -X -v ON_ERROR_STOP=1 -U postgres -d trim_connect -v start_ms="$startMs" -v end_ms="$endMs" -v cert_path="$fnCertPath"

systemctl restart webdav.service
systemctl restart smbftpd.service
systemctl restart trim_nginx.service
      `.trim();

    case "sh_replace_qnap_ssl":
      return `# *** 需要 root 权限 ***
# 注意仅支持替换证书，需本身已开启过一次 HTTPS
set -u

# 请将以下变量替换为实际值
tmpFullchainPath="\${CERTIMATE_DEPLOYER_CMDVAR_CERTIFICATE_PATH}" # 证书文件路径（与表单中保持一致）
tmpKeyPath="\${CERTIMATE_DEPLOYER_CMDVAR_PRIVATEKEY_PATH}" # 私钥文件路径（与表单中保持一致）

# 复制文件
cp -rf "$tmpFullchainPath" /etc/stunnel/backup.cert
cp -rf "$tmpKeyPath" /etc/stunnel/backup.key
cat /etc/stunnel/backup.key > /etc/stunnel/stunnel.pem
cat /etc/stunnel/backup.cert >> /etc/stunnel/stunnel.pem
chmod 600 /etc/stunnel/backup.cert
chmod 600 /etc/stunnel/backup.key
chmod 600 /etc/stunnel/stunnel.pem

# 重启服务
/etc/init.d/stunnel.sh restart
/etc/init.d/reverse_proxy.sh reload
      `.trim();
  }

  return _initPresetScript(key as Parameters<typeof _initPresetScript>[0], params);
};
