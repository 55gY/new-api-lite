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
import { Banner, Button, Card, Col, Form, Row, Typography } from '@douyinfe/semi-ui';
import { removeTrailingSlash } from '../../../helpers';
import { useTranslation } from 'react-i18next';
import {
  submitOptionUpdates,
  useSyncedCardInputs,
} from '../useSettingOptions';

const { Text } = Typography;

// 服务器地址 + Worker 代理：原系统 tab 两分区，搬入通用 tab 后保留
// 分区按钮提交语义（Worker 密钥留空不覆盖、Worker 地址清空时一并清密钥）。
const ServerWorkerSetting = (props) => {
  const { t } = useTranslation();
  const [inputs, setInputs] = useSyncedCardInputs(props.options, {
    ServerAddress: '',
    WorkerUrl: '',
    WorkerValidKey: '',
    WorkerAllowHttpImageRequestEnabled: false,
  });

  const handleChange = (field) => (value) => {
    setInputs((prev) => ({ ...prev, [field]: value }));
  };

  const submitServerAddress = async () => {
    const serverAddress = removeTrailingSlash(inputs.ServerAddress || '');
    await submitOptionUpdates(
      t,
      [{ key: 'ServerAddress', value: serverAddress }],
      props.refresh,
    );
  };

  const submitWorker = async () => {
    const workerUrl = removeTrailingSlash(inputs.WorkerUrl || '');
    const options = [
      { key: 'WorkerUrl', value: workerUrl },
      {
        key: 'WorkerAllowHttpImageRequestEnabled',
        value: inputs.WorkerAllowHttpImageRequestEnabled ? 'true' : 'false',
      },
    ];
    if (inputs.WorkerValidKey !== '' || workerUrl === '') {
      options.push({ key: 'WorkerValidKey', value: inputs.WorkerValidKey });
    }
    await submitOptionUpdates(t, options, props.refresh);
  };

  return (
    <>
      <Card>
        <Form values={inputs}>
          <Form.Section text={t('服务器地址')}>
            <Row gutter={{ xs: 8, sm: 16, md: 24, lg: 24, xl: 24, xxl: 24 }}>
              <Col xs={24} sm={24} md={24} lg={24} xl={24}>
                <Form.Input
                  field='ServerAddress'
                  label={t('服务器地址')}
                  placeholder='https://yourdomain.com'
                  extraText={t(
                    '用于生成密码重置链接等对外地址，请确保正确配置',
                  )}
                  onChange={handleChange('ServerAddress')}
                />
              </Col>
            </Row>
            <Button onClick={submitServerAddress}>
              {t('更新服务器地址')}
            </Button>
          </Form.Section>
        </Form>
      </Card>

      <Card style={{ marginTop: '10px' }}>
        <Form values={inputs}>
          <Form.Section text={t('代理设置')}>
            <Banner
              type='info'
              description={t(
                '此代理仅用于图片请求转发，Webhook通知发送等，AI API请求仍然由服务器直接发出，可在渠道设置中单独配置代理',
              )}
              style={{ marginBottom: 20, marginTop: 16 }}
            />
            <Text>
              {t('仅支持')}{' '}
              <a
                href='https://github.com/Calcium-Ion/new-api-worker'
                target='_blank'
                rel='noreferrer'
              >
                new-api-worker
              </a>{' '}
              {t('或其兼容new-api-worker格式的其他版本')}
            </Text>
            <Row gutter={{ xs: 8, sm: 16, md: 24, lg: 24, xl: 24, xxl: 24 }}>
              <Col xs={24} sm={24} md={12} lg={12} xl={12}>
                <Form.Input
                  field='WorkerUrl'
                  label={t('Worker地址')}
                  placeholder='例如：https://workername.yourdomain.workers.dev'
                  onChange={handleChange('WorkerUrl')}
                />
              </Col>
              <Col xs={24} sm={24} md={12} lg={12} xl={12}>
                <Form.Input
                  field='WorkerValidKey'
                  label={t('Worker密钥')}
                  placeholder='敏感信息不会发送到前端显示'
                  type='password'
                  onChange={handleChange('WorkerValidKey')}
                />
              </Col>
            </Row>
            <Form.Checkbox
              field='WorkerAllowHttpImageRequestEnabled'
              noLabel
              onChange={(e) =>
                handleChange('WorkerAllowHttpImageRequestEnabled')(
                  e.target.checked,
                )
              }
            >
              {t('允许 HTTP 协议图片请求（适用于自部署代理）')}
            </Form.Checkbox>
            <Button onClick={submitWorker}>{t('更新Worker设置')}</Button>
          </Form.Section>
        </Form>
      </Card>
    </>
  );
};

export default ServerWorkerSetting;
