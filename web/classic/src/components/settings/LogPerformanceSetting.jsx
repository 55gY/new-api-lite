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
import SettingsLog from '../../pages/Setting/Operation/SettingsLog';
import SettingsPerformance from '../../pages/Setting/Performance/SettingsPerformance';
import RecordIpLogSetting from './cards/RecordIpLogSetting';

// 日志与性能 tab：日志设置卡 + record_ip_log + 原性能 tab 内容
// （磁盘缓存/资源监控/服务器日志/性能统计）。
const LogPerformanceSetting = () => {
  const { inputs, loading, refresh } = useSettingOptions({
    LogConsumeEnabled: false,
    'log_setting.max_range_days': 365,
    'performance_setting.disk_cache_enabled': false,
    'performance_setting.disk_cache_threshold_mb': 10,
    'performance_setting.disk_cache_max_size_mb': 1024,
    'performance_setting.disk_cache_path': '',
    'performance_setting.monitor_enabled': false,
    'performance_setting.monitor_cpu_threshold': 90,
    'performance_setting.monitor_memory_threshold': 90,
    'performance_setting.monitor_disk_threshold': 95,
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
        <Card>
          <SettingsLog options={inputs} refresh={refresh} />
        </Card>
        <RecordIpLogSetting />
        <Card>
          <SettingsPerformance options={inputs} refresh={refresh} />
        </Card>
      </div>
    </Spin>
  );
};

export default LogPerformanceSetting;
