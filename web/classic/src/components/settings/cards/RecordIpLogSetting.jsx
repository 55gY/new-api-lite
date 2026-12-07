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

import React, { useEffect, useState } from 'react';
import { Button, Card, Form } from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import { showError, showSuccess } from '../../../helpers';
import { fetchUserSetting, saveUserSettingMerged } from '../userSetting';

// record_ip_log（原个人页隐私 tab 唯一开关）：搬入日志与性能 tab。
// 与通知接收共用 PUT /api/user/setting 全量保存，保存前取当前 setting
// 全量合并、只替换 record_ip_log，通知字段原样带回，防互清。
const RecordIpLogSetting = () => {
  const { t } = useTranslation();
  const [recordIpLog, setRecordIpLog] = useState(false);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    (async () => {
      try {
        const settings = await fetchUserSetting();
        setRecordIpLog(settings.record_ip_log === true);
      } catch (e) {
        showError(t('设置保存失败'));
      }
    })();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const save = async () => {
    setSaving(true);
    try {
      const res = await saveUserSettingMerged({
        record_ip_log: recordIpLog,
      });
      if (res.data.success) {
        showSuccess(t('设置保存成功'));
      } else {
        showError(res.data.message);
      }
    } catch (error) {
      showError(t('设置保存失败'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card>
      <Form values={{ recordIpLog }}>
        <Form.Section text={t('隐私设置')}>
          <Form.Switch
            field='recordIpLog'
            label={t('记录请求与错误日志IP')}
            checkedText={t('开')}
            uncheckedText={t('关')}
            onChange={(value) => setRecordIpLog(value)}
            extraText={t('开启后，仅"消费"和"错误"日志将记录您的客户端IP地址')}
          />
          <Button type='primary' onClick={save} loading={saving}>
            {t('保存设置')}
          </Button>
        </Form.Section>
      </Form>
    </Card>
  );
};

export default RecordIpLogSetting;
