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

import { useEffect, useRef, useState } from 'react';
import { API, showError, showSuccess, toBoolean } from '../../helpers';

// 设置 tab 共享的 option 拉取：GET /api/option/ 全量后分发给各卡片。
// initialInputs 是本 tab 全部字段的登记表：布尔字段必须以布尔初值登记，
// 否则回填时拿到字符串 "true"/"false"，开关与 diff 都会错位。
// 以 Enabled/enabled 结尾的键同样按布尔转换（与模型 tab 原有规则一致）。
// jsonKeys 里的键回填时做 JSON 美化（模型 tab 原有规则）。
export function useSettingOptions(initialInputs, { jsonKeys = [] } = {}) {
  const [inputs, setInputs] = useState(initialInputs);
  const [loading, setLoading] = useState(false);
  const initialRef = useRef(initialInputs);

  const getOptions = async () => {
    const res = await API.get('/api/option/');
    const { success, message, data } = res.data;
    if (!success) {
      showError(message);
      return;
    }
    const initial = initialRef.current;
    const newInputs = { ...initial };
    data.forEach((item) => {
      let value = item.value;
      if (jsonKeys.includes(item.key) && value !== '') {
        try {
          value = JSON.stringify(JSON.parse(value), null, 2);
        } catch (e) {
          // 保留原始值让用户能修正，避免页面崩溃。
          console.error(`Invalid JSON for option ${item.key}:`, e);
        }
      }
      if (
        typeof initial[item.key] === 'boolean' ||
        item.key.endsWith('Enabled') ||
        item.key.endsWith('enabled')
      ) {
        newInputs[item.key] = toBoolean(value);
      } else {
        newInputs[item.key] = value;
      }
    });
    setInputs(newInputs);
  };

  const refresh = async () => {
    try {
      setLoading(true);
      await getOptions();
    } catch (error) {
      showError('刷新失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return { inputs, loading, refresh };
}

// 原系统 tab 分区提交的共享实现：逐键 PUT /api/option/，全部成功才提示
// 更新成功并刷新父壳；任一失败提示后端 message 并停下。
export async function submitOptionUpdates(t, options, refresh) {
  try {
    for (const opt of options) {
      const res = await API.put('/api/option/', {
        key: opt.key,
        value:
          typeof opt.value === 'boolean' ? opt.value.toString() : opt.value,
      });
      if (!res.data.success) {
        showError(res.data.message);
        return false;
      }
    }
  } catch (error) {
    showError(t('更新失败'));
    return false;
  }
  showSuccess(t('更新成功'));
  if (refresh) {
    await refresh();
  }
  return true;
}

// 原系统/其他 tab 分区的本地状态同步：只把服务端值发生变化的键同步进
// 本地 inputs，未变化键的未保存编辑不被同 tab 其他卡片的刷新冲掉。
// syncedRef 记录最近一次同步的服务端值，供分区 diff 保存比对。
export function useSyncedCardInputs(options, initialInputs) {
  const [inputs, setInputs] = useState(initialInputs);
  const syncedRef = useRef({});
  const keysRef = useRef(Object.keys(initialInputs));

  useEffect(() => {
    const updates = {};
    for (const key of keysRef.current) {
      if (
        options[key] !== undefined &&
        options[key] !== syncedRef.current[key]
      ) {
        updates[key] = options[key];
        syncedRef.current[key] = options[key];
      }
    }
    if (Object.keys(updates).length > 0) {
      setInputs((prev) => ({ ...prev, ...updates }));
    }
  }, [options]);

  return [inputs, setInputs, syncedRef];
}
