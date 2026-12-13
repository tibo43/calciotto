// The API's own error text, in the player's language, only when the
// response carries one of its known codes (chat_message_too_long,
// rate_limited...), never a raw server message. '' otherwise.
import { i18n } from '@/i18n';

export function apiErrorText(error) {
  const data = error?.response?.data;
  const code = data?.code;
  if (typeof code !== 'string' || !i18n.global.te(`apiError.${code}`, 'en')) return '';
  const params = data.params && typeof data.params === 'object' ? data.params : {};
  return i18n.global.t(`apiError.${code}`, params);
}
