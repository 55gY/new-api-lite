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

import React, { useEffect, useRef, useState } from 'react';
import {
  Button,
  Card,
  Col,
  Form,
  Radio,
  Row,
  TagInput,
  Typography,
} from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import {
  submitOptionUpdates,
  useSyncedCardInputs,
} from '../useSettingOptions';

const { Text } = Typography;

const parseList = (value, fallback = []) => {
  if (Array.isArray(value)) return value;
  try {
    const parsed = value ? JSON.parse(value) : fallback;
    return Array.isArray(parsed) ? parsed : fallback;
  } catch (e) {
    return fallback;
  }
};

// SSRF 防护：原系统 tab 分区，搬入安全 tab 后保留原保存语义——
// 三个复选框即时单键提交，域名/IP 过滤模式与列表、端口按分区按钮提交。
const SsrfSetting = (props) => {
  const { t } = useTranslation();
  const [inputs, setInputs] = useSyncedCardInputs(props.options, {
    'fetch_setting.enable_ssrf_protection': true,
    'fetch_setting.allow_private_ip': false,
    'fetch_setting.apply_ip_filter_for_domain': true,
    'fetch_setting.domain_filter_mode': false,
    'fetch_setting.ip_filter_mode': false,
  });
  const [domainList, setDomainList] = useState([]);
  const [ipList, setIpList] = useState([]);
  const [allowedPorts, setAllowedPorts] = useState([]);
  const syncedListsRef = useRef({});

  // 列表类键在 option 中是 JSON 字符串，服务端值变化时才同步，
  // 避免同 tab 其他卡片刷新冲掉未保存的列表编辑。
  useEffect(() => {
    const syncList = (key, setter, fallback) => {
      const raw = props.options[key];
      if (raw !== undefined && raw !== syncedListsRef.current[key]) {
        syncedListsRef.current[key] = raw;
        setter(parseList(raw, fallback));
      }
    };
    syncList('fetch_setting.domain_list', setDomainList, []);
    syncList('fetch_setting.ip_list', setIpList, []);
    syncList('fetch_setting.allowed_ports', setAllowedPorts, [
      '80',
      '443',
      '8080',
      '8443',
    ]);
  }, [props.options]);

  const domainFilterMode = !!inputs['fetch_setting.domain_filter_mode'];
  const ipFilterMode = !!inputs['fetch_setting.ip_filter_mode'];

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

  const submitSSRF = async () => {
    await submitOptionUpdates(
      t,
      [
        { key: 'fetch_setting.domain_filter_mode', value: domainFilterMode },
        {
          key: 'fetch_setting.domain_list',
          value: JSON.stringify(domainList),
        },
        { key: 'fetch_setting.ip_filter_mode', value: ipFilterMode },
        { key: 'fetch_setting.ip_list', value: JSON.stringify(ipList) },
        {
          key: 'fetch_setting.allowed_ports',
          value: JSON.stringify(allowedPorts),
        },
      ],
      props.refresh,
    );
  };

  return (
    <Card>
      <Form values={inputs}>
        <Form.Section text={t('SSRF防护设置')}>
          <Text extraText={t('SSRF防护详细说明')}>
            {t('配置服务器端请求伪造(SSRF)防护，用于保护内网资源安全')}
          </Text>
          <Row gutter={{ xs: 8, sm: 16, md: 24, lg: 24, xl: 24, xxl: 24 }}>
            <Col xs={24} sm={24} md={24} lg={24} xl={24}>
              <Form.Checkbox
                field='fetch_setting.enable_ssrf_protection'
                noLabel
                extraText={t('SSRF防护开关详细说明')}
                onChange={(e) =>
                  handleCheckboxChange(
                    'fetch_setting.enable_ssrf_protection',
                    e,
                  )
                }
              >
                {t('启用SSRF防护（推荐开启以保护服务器安全）')}
              </Form.Checkbox>
            </Col>
          </Row>

          <Row
            gutter={{ xs: 8, sm: 16, md: 24, lg: 24, xl: 24, xxl: 24 }}
            style={{ marginTop: 16 }}
          >
            <Col xs={24} sm={24} md={24} lg={24} xl={24}>
              <Form.Checkbox
                field='fetch_setting.allow_private_ip'
                noLabel
                extraText={t('私有IP访问详细说明')}
                onChange={(e) =>
                  handleCheckboxChange('fetch_setting.allow_private_ip', e)
                }
              >
                {t('允许访问私有IP地址（127.0.0.1、192.168.x.x等内网地址）')}
              </Form.Checkbox>
            </Col>
          </Row>

          <Row
            gutter={{ xs: 8, sm: 16, md: 24, lg: 24, xl: 24, xxl: 24 }}
            style={{ marginTop: 16 }}
          >
            <Col xs={24} sm={24} md={24} lg={24} xl={24}>
              <Form.Checkbox
                field='fetch_setting.apply_ip_filter_for_domain'
                noLabel
                extraText={t('域名IP过滤详细说明')}
                onChange={(e) =>
                  handleCheckboxChange(
                    'fetch_setting.apply_ip_filter_for_domain',
                    e,
                  )
                }
                style={{ marginBottom: 8 }}
              >
                {t('对域名启用 IP 过滤（推荐开启）')}
              </Form.Checkbox>
              <Text strong>
                {t(domainFilterMode ? '域名白名单' : '域名黑名单')}
              </Text>
              <Text
                type='secondary'
                style={{ display: 'block', marginBottom: 8 }}
              >
                {t('支持通配符格式，如：example.com, *.api.example.com')}
              </Text>
              <Radio.Group
                type='button'
                value={domainFilterMode ? 'whitelist' : 'blacklist'}
                onChange={(val) => {
                  const selected = val && val.target ? val.target.value : val;
                  setInputs((prev) => ({
                    ...prev,
                    'fetch_setting.domain_filter_mode':
                      selected === 'whitelist',
                  }));
                }}
                style={{ marginBottom: 8 }}
              >
                <Radio value='whitelist'>{t('白名单')}</Radio>
                <Radio value='blacklist'>{t('黑名单')}</Radio>
              </Radio.Group>
              <TagInput
                value={domainList}
                onChange={setDomainList}
                placeholder={t('输入域名后回车，如：example.com')}
                style={{ width: '100%' }}
              />
            </Col>
          </Row>

          <Row
            gutter={{ xs: 8, sm: 16, md: 24, lg: 24, xl: 24, xxl: 24 }}
            style={{ marginTop: 16 }}
          >
            <Col xs={24} sm={24} md={24} lg={24} xl={24}>
              <Text strong>{t(ipFilterMode ? 'IP白名单' : 'IP黑名单')}</Text>
              <Text
                type='secondary'
                style={{ display: 'block', marginBottom: 8 }}
              >
                {t('支持CIDR格式，如：8.8.8.8, 192.168.1.0/24')}
              </Text>
              <Radio.Group
                type='button'
                value={ipFilterMode ? 'whitelist' : 'blacklist'}
                onChange={(val) => {
                  const selected = val && val.target ? val.target.value : val;
                  setInputs((prev) => ({
                    ...prev,
                    'fetch_setting.ip_filter_mode': selected === 'whitelist',
                  }));
                }}
                style={{ marginBottom: 8 }}
              >
                <Radio value='whitelist'>{t('白名单')}</Radio>
                <Radio value='blacklist'>{t('黑名单')}</Radio>
              </Radio.Group>
              <TagInput
                value={ipList}
                onChange={setIpList}
                placeholder={t('输入IP地址后回车，如：8.8.8.8')}
                style={{ width: '100%' }}
              />
            </Col>
          </Row>

          <Row
            gutter={{ xs: 8, sm: 16, md: 24, lg: 24, xl: 24, xxl: 24 }}
            style={{ marginTop: 16 }}
          >
            <Col xs={24} sm={24} md={24} lg={24} xl={24}>
              <Text strong>{t('允许的端口')}</Text>
              <Text
                type='secondary'
                style={{ display: 'block', marginBottom: 8 }}
              >
                {t('支持单个端口和端口范围，如：80, 443, 8000-8999')}
              </Text>
              <TagInput
                value={allowedPorts}
                onChange={setAllowedPorts}
                placeholder={t('输入端口后回车，如：80 或 8000-8999')}
                style={{ width: '100%' }}
              />
              <Text
                type='secondary'
                style={{ display: 'block', marginBottom: 8 }}
              >
                {t('端口配置详细说明')}
              </Text>
            </Col>
          </Row>

          <Button onClick={submitSSRF} style={{ marginTop: 16 }}>
            {t('更新SSRF防护设置')}
          </Button>
        </Form.Section>
      </Form>
    </Card>
  );
};

export default SsrfSetting;
