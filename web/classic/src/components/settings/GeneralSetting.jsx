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
import { Spin } from '@douyinfe/semi-ui';
import { useSettingOptions } from './useSettingOptions';
import SiteIdentitySetting from './cards/SiteIdentitySetting';
import ServerWorkerSetting from './cards/ServerWorkerSetting';
import SystemInfoSetting from './cards/SystemInfoSetting';
import SettingsSidebarModulesAdmin from '../../pages/Setting/Operation/SettingsSidebarModulesAdmin';

// 通用 tab：个性化（系统名称/Logo/页脚）+ 服务器地址/Worker 代理 +
// 侧边栏管理（全局层）+ 系统信息。
const GeneralSetting = () => {
  const { inputs, loading, refresh } = useSettingOptions({
    SystemName: '',
    Logo: '',
    Footer: '',
    ServerAddress: '',
    WorkerUrl: '',
    WorkerValidKey: '',
    WorkerAllowHttpImageRequestEnabled: false,
    SidebarModulesAdmin: '',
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
        <SiteIdentitySetting options={inputs} refresh={refresh} />
        <ServerWorkerSetting options={inputs} refresh={refresh} />
        <SettingsSidebarModulesAdmin options={inputs} refresh={refresh} />
        <SystemInfoSetting />
      </div>
    </Spin>
  );
};

export default GeneralSetting;
