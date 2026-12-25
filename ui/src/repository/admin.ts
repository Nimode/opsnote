import { COLLECTION_NAME_ADMIN, getPocketBase } from "./_pocketbase";

const pb = getPocketBase();
const pbco = pb.collection(COLLECTION_NAME_ADMIN);

export interface LoginCaptcha {
  required: boolean;
  id?: string;
  image?: string;
  expiresIn?: number;
}
export const getLoginCaptcha = async (identity: string): Promise<LoginCaptcha> => {
  const response = await pb.send<{ data: LoginCaptcha }>("/api/security/login-captcha", { method: "POST", body: { identity }, requestKey: null });
  return response.data;
};
export const authWithPassword = (username: string, password: string, captcha?: { captchaId: string; captchaCode: string; factorCode?: string }) => {
  return pbco.authWithPassword(username, password, captcha ? { body: { identity: username, password, ...captcha } } : undefined);
};
export const requestLoginOTP = (email: string) => pbco.requestOTP(email);
export const authWithLoginOTP = (otpId: string, code: string, mfaId: string) => pbco.authWithOTP(otpId, code, { body: { otpId, password: code, mfaId } });

export const getAuthStore = () => {
  return pb.authStore;
};

export const save = (data: { email: string } | { password: string; passwordConfirm: string }) => {
  return pbco.update(getAuthStore().record?.id || "", data);
};
