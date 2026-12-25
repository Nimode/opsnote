/**
 * PocketBase 的 `_superusers.email` 是系统字段，服务端强制校验邮箱格式，
 * 无法直接存入 `admin` 这类纯用户名。
 *
 * 这里做一层「用户名 ↔ 邮箱」的转换：
 *   - 输入不含 @ 时，自动补上内部域名后缀
 *   - 显示时再把该后缀去掉，界面上呈现的就是纯用户名
 *
 * 注意：带 @ 的输入（真实邮箱）会原样保留，不受影响。
 */

const LOCAL_DOMAIN = "@opsnote.local";

/** 把用户输入转成后端可接受的 identity */
export function normalizeIdentity(input: string): string {
  const value = (input ?? "").trim();
  if (!value) return value;
  return value.includes("@") ? value : `${value}${LOCAL_DOMAIN}`;
}

/** 把后端存的 identity 转成界面展示的用户名 */
export function displayIdentity(email?: string): string {
  const value = (email ?? "").trim();
  if (!value) return "";
  return value.toLowerCase().endsWith(LOCAL_DOMAIN) ? value.slice(0, -LOCAL_DOMAIN.length) : value;
}
