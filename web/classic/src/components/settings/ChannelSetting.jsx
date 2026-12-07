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
import SettingsGeneral from '../../pages/Setting/Operation/SettingsGeneral';
import SettingsMonitoring from '../../pages/Setting/Operation/SettingsMonitoring';
import SettingsChannelAffinity from '../../pages/Setting/Operation/SettingsChannelAffinity';
import PingSetting from './cards/PingSetting';

// 渠道 tab：失败重试/令牌数量上限 + 监控卡 + 渠道亲和性 + Ping 保活。
const ChannelSetting = () => {
  const { inputs, loading, refresh } = useSettingOptions({
    RetryTimes: 0,
    'token_setting.max_user_tokens': 1000,
    ChannelDisableThreshold: 0,
    AutomaticDisableChannelEnabled: false,
    AutomaticEnableChannelEnabled: false,
    AutomaticDisableKeywords: '',
    AutomaticDisableStatusCodes: '401',
    AutomaticRetryStatusCodes:
      '100-199,300-399,401-407,409-499,500-503,505-523,525-599',
    'monitor_setting.auto_test_channel_enabled': false,
    'monitor_setting.auto_test_channel_minutes': 10,
    'channel_affinity_setting.enabled': true,
    'channel_affinity_setting.switch_on_success': true,
    'channel_affinity_setting.max_entries': 100000,
    'channel_affinity_setting.default_ttl_seconds': 3600,
    'channel_affinity_setting.rules': '[]',
    'general_setting.ping_interval_enabled': false,
    'general_setting.ping_interval_seconds': 60,
  });

  return (
    <Spin spinning={loading} size='large'>
      <Card style={{ marginTop: '10px' }}>
        <SettingsGeneral options={inputs} refresh={refresh} />
      </Card>
      <Card style={{ marginTop: '10px' }}>
        <SettingsMonitoring options={inputs} refresh={refresh} />
      </Card>
      <Card style={{ marginTop: '10px' }}>
        <SettingsChannelAffinity options={inputs} refresh={refresh} />
      </Card>
      <Card style={{ marginTop: '10px' }}>
        <PingSetting options={inputs} refresh={refresh} />
      </Card>
    </Spin>
  );
};

export default ChannelSetting;
