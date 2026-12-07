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

import React, { useEffect, useState } from 'react';
import { Layout, TabPane, Tabs } from '@douyinfe/semi-ui';
import { useNavigate, useLocation } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import {
  Settings,
  Layers,
  Shapes,
  ShieldCheck,
  Bell,
  Activity,
  User,
  DatabaseBackup,
} from 'lucide-react';

import { isRoot } from '../../helpers';
import GeneralSetting from '../../components/settings/GeneralSetting';
import ChannelSetting from '../../components/settings/ChannelSetting';
import ModelSetting from '../../components/settings/ModelSetting';
import SecuritySetting from '../../components/settings/SecuritySetting';
import NotificationSetting from '../../components/settings/NotificationSetting';
import LogPerformanceSetting from '../../components/settings/LogPerformanceSetting';
import AccountSetting from '../../components/settings/AccountSetting';
import ConfigBackupSetting from '../../components/settings/ConfigBackupSetting';

// 旧 6 tab 书签映射到新 8 tab，避免旧链接落空。
const LEGACY_TAB_MAP = {
  operation: 'channel',
  system: 'security',
  other: 'general',
  performance: 'log-performance',
};

const TAB_KEYS = [
  'general',
  'channel',
  'models',
  'security',
  'notification',
  'log-performance',
  'account',
  'backup',
];

const Setting = () => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const [tabActiveKey, setTabActiveKey] = useState('general');
  let panes = [];

  if (isRoot()) {
    const tabLabel = (Icon, text) => (
      <span style={{ display: 'flex', alignItems: 'center', gap: '5px' }}>
        <Icon size={18} />
        {t(text)}
      </span>
    );
    panes = [
      {
        tab: tabLabel(Settings, '通用设置'),
        content: <GeneralSetting />,
        itemKey: 'general',
      },
      {
        tab: tabLabel(Layers, '渠道设置'),
        content: <ChannelSetting />,
        itemKey: 'channel',
      },
      {
        tab: tabLabel(Shapes, '模型设置'),
        content: <ModelSetting />,
        itemKey: 'models',
      },
      {
        tab: tabLabel(ShieldCheck, '安全设置'),
        content: <SecuritySetting />,
        itemKey: 'security',
      },
      {
        tab: tabLabel(Bell, '通知设置'),
        content: <NotificationSetting />,
        itemKey: 'notification',
      },
      {
        tab: tabLabel(Activity, '日志与性能'),
        content: <LogPerformanceSetting />,
        itemKey: 'log-performance',
      },
      {
        tab: tabLabel(User, '账户设置'),
        content: <AccountSetting />,
        itemKey: 'account',
      },
      {
        tab: tabLabel(DatabaseBackup, '配置备份'),
        content: <ConfigBackupSetting />,
        itemKey: 'backup',
      },
    ];
  }
  const onChangeTab = (key) => {
    setTabActiveKey(key);
    navigate(`?tab=${key}`);
  };
  useEffect(() => {
    const searchParams = new URLSearchParams(window.location.search);
    const tab = searchParams.get('tab');
    const resolved = LEGACY_TAB_MAP[tab] || tab;
    if (resolved && TAB_KEYS.includes(resolved)) {
      if (resolved !== tab) {
        navigate(`?tab=${resolved}`, { replace: true });
      }
      setTabActiveKey(resolved);
    } else {
      onChangeTab('general');
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [location.search]);
  return (
    <div className='mt-[60px] px-2'>
      <Layout>
        <Layout.Content>
          <Tabs
            type='card'
            collapsible
            activeKey={tabActiveKey}
            onChange={(key) => onChangeTab(key)}
          >
            {panes.map((pane) => (
              <TabPane itemKey={pane.itemKey} tab={pane.tab} key={pane.itemKey}>
                {tabActiveKey === pane.itemKey && pane.content}
              </TabPane>
            ))}
          </Tabs>
        </Layout.Content>
      </Layout>
    </div>
  );
};

export default Setting;
