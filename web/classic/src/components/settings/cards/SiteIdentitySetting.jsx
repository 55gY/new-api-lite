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

import React, { useState } from 'react';
import { Banner, Button, Card, Form } from '@douyinfe/semi-ui';
import { API, showError, showSuccess } from '../../../helpers';
import { useTranslation } from 'react-i18next';
import { useSyncedCardInputs } from '../useSettingOptions';

// 个性化设置（系统名称/Logo/页脚）：原其他 tab 逐项按钮单键提交，
// 搬入通用 tab 后保留原保存语义，数据改由父壳分发。
const SiteIdentitySetting = (props) => {
  const { t } = useTranslation();
  const [inputs, setInputs] = useSyncedCardInputs(props.options, {
    SystemName: '',
    Logo: '',
    Footer: '',
  });
  const [loadingInput, setLoadingInput] = useState({
    SystemName: false,
    Logo: false,
    Footer: false,
  });

  const updateOption = async (key, value) => {
    const res = await API.put('/api/option/', { key, value });
    const { success, message } = res.data;
    if (success) {
      setInputs((prev) => ({ ...prev, [key]: value }));
      return true;
    }
    showError(message);
    return false;
  };

  const handleInputChange = (value, e) => {
    const name = e.target.id;
    setInputs((prev) => ({ ...prev, [name]: value }));
  };

  const submit = async (key, successText, failText) => {
    try {
      setLoadingInput((prev) => ({ ...prev, [key]: true }));
      const ok = await updateOption(key, inputs[key]);
      if (!ok) return;
      showSuccess(t(successText));
      if (props.refresh) {
        await props.refresh();
      }
    } catch (error) {
      console.error(t(failText), error);
      showError(t(failText));
    } finally {
      setLoadingInput((prev) => ({ ...prev, [key]: false }));
    }
  };

  return (
    <Form values={inputs}>
      <Card>
        <Form.Section text={t('个性化设置')}>
          <Form.Input
            label={t('系统名称')}
            placeholder={t('在此输入系统名称')}
            field={'SystemName'}
            onChange={handleInputChange}
          />
          <Button
            onClick={() =>
              submit('SystemName', '系统名称已更新', '系统名称更新失败')
            }
            loading={loadingInput['SystemName']}
          >
            {t('设置系统名称')}
          </Button>
          <Form.Input
            label={t('Logo 图片地址')}
            placeholder={t('在此输入 Logo 图片地址')}
            field={'Logo'}
            onChange={handleInputChange}
          />
          <Button
            onClick={() => submit('Logo', 'Logo 已更新', 'Logo 更新失败')}
            loading={loadingInput['Logo']}
          >
            {t('设置 Logo')}
          </Button>
          <Banner
            fullMode={false}
            type='info'
            description={t(
              '移除 One API 的版权标识必须首先获得授权，项目维护需要花费大量精力，如果本项目对你有意义，请主动支持本项目',
            )}
            closeIcon={null}
            style={{ marginTop: 15 }}
          />
          <Form.Input
            label={t('页脚')}
            placeholder={t('在此输入新的页脚，留空则使用默认页脚，支持 HTML 代码')}
            field={'Footer'}
            onChange={handleInputChange}
          />
          <Button
            onClick={() =>
              submit('Footer', '页脚内容已更新', '页脚内容更新失败')
            }
            loading={loadingInput['Footer']}
          >
            {t('设置页脚')}
          </Button>
        </Form.Section>
      </Card>
    </Form>
  );
};

export default SiteIdentitySetting;
