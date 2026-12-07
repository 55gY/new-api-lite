/*
Copyright (C) 2025 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

import { API } from '../../helpers';

// PUT /api/user/setting 是全量保存：后端从现有配置出发，但通知字段按
// 请求覆盖、非当前通知类型的渠道专属字段会被清空，record_ip_log 缺省
// 即 false。通知接收（通知 tab）与 record_ip_log（日志与性能 tab）拆开
// 保存后，任一侧只发自己字段都会清掉另一侧。因此两侧保存前都先取
// 当前 setting 全量合并，只替换自己管理的字段再发送。

const NOTIFY_TYPES = ['email', 'webhook', 'bark', 'gotify'];

export const parseUserSetting = (setting) => {
  if (!setting) return {};
  if (typeof setting === 'object') return setting;
  try {
    return JSON.parse(setting);
  } catch (e) {
    return {};
  }
};

// 取当前用户 setting（GET /api/user/self 的 setting JSON）。
export const fetchUserSetting = async () => {
  const res = await API.get('/api/user/self');
  if (!res.data.success) {
    throw new Error(res.data.message || '获取用户设置失败');
  }
  return parseUserSetting(res.data.data?.setting);
};

// 把 setting JSON 转成 PUT /api/user/setting 的全量请求体。
// notify_type 缺失/非法时回退 email，避免日志 tab 保存被后端校验拦下。
export const buildUserSettingPayload = (setting) => ({
  notify_type: NOTIFY_TYPES.includes(setting.notify_type)
    ? setting.notify_type
    : 'email',
  webhook_url: setting.webhook_url || '',
  webhook_secret: setting.webhook_secret || '',
  notification_email: setting.notification_email || '',
  bark_url: setting.bark_url || '',
  gotify_url: setting.gotify_url || '',
  gotify_token: setting.gotify_token || '',
  gotify_priority:
    setting.gotify_priority !== undefined ? setting.gotify_priority : 5,
  upstream_model_update_notify_enabled:
    setting.upstream_model_update_notify_enabled === true,
  record_ip_log: setting.record_ip_log === true,
});

// 保存前取当前 setting 合并 overrides 后全量发送，返回接口响应。
export const saveUserSettingMerged = async (overrides) => {
  const current = await fetchUserSetting();
  const payload = { ...buildUserSettingPayload(current), ...overrides };
  return API.put('/api/user/setting', payload);
};
