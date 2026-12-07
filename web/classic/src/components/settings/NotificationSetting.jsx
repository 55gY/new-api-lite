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
import SmtpSetting from './cards/SmtpSetting';
import NotificationReceiveSetting from './cards/NotificationReceiveSetting';

// 通知 tab：SMTP（发送）+ 通知接收方式。
const NotificationSetting = () => {
  const { inputs, loading, refresh } = useSettingOptions({
    SMTPServer: '',
    SMTPPort: '',
    SMTPAccount: '',
    SMTPFrom: '',
    SMTPToken: '',
    SMTPSSLEnabled: false,
    SMTPForceAuthLogin: false,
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
        <SmtpSetting options={inputs} refresh={refresh} />
        <NotificationReceiveSetting />
      </div>
    </Spin>
  );
};

export default NotificationSetting;
