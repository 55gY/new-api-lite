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

// SMTP 发送配置：原系统 tab 分区，搬入通知 tab 后保留原保存语义——
// SSL/强制 AUTH LOGIN 复选框即时单键提交，文本字段按分区按钮 diff
// 提交（端口/凭证留空不覆盖）。SMTPToken 为敏感键不回填。
const SmtpSetting = (props) => {
  const { t } = useTranslation();
  const [inputs, setInputs, syncedRef] = useSyncedCardInputs(props.options, {
    SMTPServer: '',
    SMTPPort: '',
    SMTPAccount: '',
    SMTPFrom: '',
    SMTPToken: '',
    SMTPSSLEnabled: false,
    SMTPForceAuthLogin: false,
  });

  const handleChange = (field) => (value) => {
    setInputs((prev) => ({ ...prev, [field]: value }));
  };

  const handleCheckboxChange = async (optionKey, event) => {
    const value = event.target.checked;
    setInputs((prev) => ({ ...prev, [optionKey]: value }));
    const ok = await submitOptionUpdates(
      t,
      [{ key: optionKey, value }],
      props.refresh,
    );
    if (!ok && props.refresh) {
      await props.refresh();
    }
  };

  const submitSMTP = async () => {
    const origin = syncedRef.current;
    const options = [];
    if (origin['SMTPServer'] !== inputs.SMTPServer) {
      options.push({ key: 'SMTPServer', value: inputs.SMTPServer });
    }
    if (origin['SMTPAccount'] !== inputs.SMTPAccount) {
      options.push({ key: 'SMTPAccount', value: inputs.SMTPAccount });
    }
    if (origin['SMTPFrom'] !== inputs.SMTPFrom) {
      options.push({ key: 'SMTPFrom', value: inputs.SMTPFrom });
    }
    if (origin['SMTPPort'] !== inputs.SMTPPort && inputs.SMTPPort !== '') {
      options.push({ key: 'SMTPPort', value: inputs.SMTPPort });
    }
    if (
      origin['SMTPToken'] !== inputs.SMTPToken &&
      inputs.SMTPToken !== ''
    ) {
      options.push({ key: 'SMTPToken', value: inputs.SMTPToken });
    }
    if (options.length > 0) {
      await submitOptionUpdates(t, options, props.refresh);
    }
  };

  return (
    <Card>
      <Form values={inputs}>
        <Form.Section text={t('配置 SMTP')}>
          <Text>{t('用以支持系统的邮件发送')}</Text>
          <Row gutter={{ xs: 8, sm: 16, md: 24, lg: 24, xl: 24, xxl: 24 }}>
            <Col xs={24} sm={24} md={8} lg={8} xl={8}>
              <Form.Input
                field='SMTPServer'
                label={t('SMTP 服务器地址')}
                onChange={handleChange('SMTPServer')}
              />
            </Col>
            <Col xs={24} sm={24} md={8} lg={8} xl={8}>
              <Form.Input
                field='SMTPPort'
                label={t('SMTP 端口')}
                onChange={handleChange('SMTPPort')}
              />
            </Col>
            <Col xs={24} sm={24} md={8} lg={8} xl={8}>
              <Form.Input
                field='SMTPAccount'
                label={t('SMTP 账户')}
                onChange={handleChange('SMTPAccount')}
              />
            </Col>
          </Row>
          <Row
            gutter={{ xs: 8, sm: 16, md: 24, lg: 24, xl: 24, xxl: 24 }}
            style={{ marginTop: 16 }}
          >
            <Col xs={24} sm={24} md={8} lg={8} xl={8}>
              <Form.Input
                field='SMTPFrom'
                label={t('SMTP 发送者邮箱')}
                onChange={handleChange('SMTPFrom')}
              />
            </Col>
            <Col xs={24} sm={24} md={8} lg={8} xl={8}>
              <Form.Input
                field='SMTPToken'
                label={t('SMTP 访问凭证')}
                type='password'
                placeholder='敏感信息不会发送到前端显示'
                onChange={handleChange('SMTPToken')}
              />
            </Col>
            <Col xs={24} sm={24} md={8} lg={8} xl={8}>
              <Form.Checkbox
                field='SMTPSSLEnabled'
                noLabel
                onChange={(e) => handleCheckboxChange('SMTPSSLEnabled', e)}
              >
                {t('启用SMTP SSL')}
              </Form.Checkbox>
              <Form.Checkbox
                field='SMTPForceAuthLogin'
                noLabel
                onChange={(e) =>
                  handleCheckboxChange('SMTPForceAuthLogin', e)
                }
              >
                {t('强制使用 AUTH LOGIN')}
              </Form.Checkbox>
            </Col>
          </Row>
          <Button onClick={submitSMTP}>{t('保存 SMTP 设置')}</Button>
        </Form.Section>
      </Form>
    </Card>
  );
};

export default SmtpSetting;
