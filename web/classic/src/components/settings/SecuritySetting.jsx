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
import { Card, Spin } from '@douyinfe/semi-ui';
import { useSettingOptions } from './useSettingOptions';
import SsrfSetting from './cards/SsrfSetting';
import TurnstileSetting from './cards/TurnstileSetting';
import SettingsSensitiveWords from '../../pages/Setting/Operation/SettingsSensitiveWords';

// 安全 tab：SSRF 防护 + Turnstile（开关与密钥同区）+ 屏蔽词过滤。
const SecuritySetting = () => {
  const { inputs, loading, refresh } = useSettingOptions({
    'fetch_setting.enable_ssrf_protection': true,
    'fetch_setting.allow_private_ip': false,
    'fetch_setting.apply_ip_filter_for_domain': true,
    'fetch_setting.domain_filter_mode': false,
    'fetch_setting.ip_filter_mode': false,
    'fetch_setting.domain_list': '[]',
    'fetch_setting.ip_list': '[]',
    'fetch_setting.allowed_ports': '[]',
    TurnstileCheckEnabled: false,
    TurnstileSiteKey: '',
    TurnstileSecretKey: '',
    CheckSensitiveEnabled: false,
    CheckSensitiveOnPromptEnabled: false,
    SensitiveWords: '',
  });

  return (
    <Spin spinning={loading} size='large'>
      <div
        style={{
          display: 'flex',
          flexDirection: 'column',
          gap: '10px',
          marginTop: '10px',
        }}
      >
        <SsrfSetting options={inputs} refresh={refresh} />
        <TurnstileSetting options={inputs} refresh={refresh} />
        <Card>
          <SettingsSensitiveWords options={inputs} refresh={refresh} />
        </Card>
      </div>
    </Spin>
  );
};

export default SecuritySetting;
