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

import React from 'react';
import { Button, Card, Col, Form, Row, Typography } from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import {
  submitOptionUpdates,
  useSyncedCardInputs,
} from '../useSettingOptions';

const { Text } = Typography;

// Turnstile 开关与密钥同区（原系统 tab 分两区）：开关即时单键提交，
// 密钥按分区按钮 diff 提交（Secret 留空不覆盖），保留原保存语义。
// Site/Secret Key 为敏感键，GET /api/option/ 不回填，输入框恒为空起步。
const TurnstileSetting = (props) => {
  const { t } = useTranslation();
  const [inputs, setInputs, syncedRef] = useSyncedCardInputs(props.options, {
    TurnstileCheckEnabled: false,
    TurnstileSiteKey: '',
    TurnstileSecretKey: '',
  });

  const handleChange = (field) => (value) => {
    setInputs((prev) => ({ ...prev, [field]: value }));
  };

  const handleCheckboxChange = async (event) => {
    const value = event.target.checked;
    setInputs((prev) => ({ ...prev, TurnstileCheckEnabled: value }));
    const ok = await submitOptionUpdates(
      t,
      [{ key: 'TurnstileCheckEnabled', value }],
      props.refresh,
    );
    if (!ok && props.refresh) {
      await props.refresh();
    }
  };

  const submitTurnstile = async () => {
    const origin = syncedRef.current;
    const options = [];
    if (origin['TurnstileSiteKey'] !== inputs.TurnstileSiteKey) {
      options.push({
        key: 'TurnstileSiteKey',
        value: inputs.TurnstileSiteKey,
      });
    }
    if (
      origin['TurnstileSecretKey'] !== inputs.TurnstileSecretKey &&
      inputs.TurnstileSecretKey !== ''
    ) {
      options.push({
        key: 'TurnstileSecretKey',
        value: inputs.TurnstileSecretKey,
      });
    }
    if (options.length > 0) {
      await submitOptionUpdates(t, options, props.refresh);
    }
  };

  return (
    <Card>
      <Form values={inputs}>
        <Form.Section text={t('配置 Turnstile')}>
          <Text>{t('用以支持用户校验')}</Text>
          <Row gutter={{ xs: 8, sm: 16, md: 24, lg: 24, xl: 24, xxl: 24 }}>
            <Col xs={24} sm={24} md={12} lg={12} xl={12}>
              <Form.Checkbox
                field='TurnstileCheckEnabled'
                noLabel
                onChange={handleCheckboxChange}
              >
                {t('允许 Turnstile 用户校验')}
              </Form.Checkbox>
            </Col>
          </Row>
          <Row gutter={{ xs: 8, sm: 16, md: 24, lg: 24, xl: 24, xxl: 24 }}>
            <Col xs={24} sm={24} md={12} lg={12} xl={12}>
              <Form.Input
                field='TurnstileSiteKey'
                label={t('Turnstile Site Key')}
                placeholder={t('敏感信息不会发送到前端显示')}
                onChange={handleChange('TurnstileSiteKey')}
              />
            </Col>
            <Col xs={24} sm={24} md={12} lg={12} xl={12}>
              <Form.Input
                field='TurnstileSecretKey'
                label={t('Turnstile Secret Key')}
                type='password'
                placeholder={t('敏感信息不会发送到前端显示')}
                onChange={handleChange('TurnstileSecretKey')}
              />
            </Col>
          </Row>
          <Button onClick={submitTurnstile}>
            {t('保存 Turnstile 设置')}
          </Button>
        </Form.Section>
      </Form>
    </Card>
  );
};

export default TurnstileSetting;
