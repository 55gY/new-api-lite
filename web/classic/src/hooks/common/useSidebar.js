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

import { useMemo, useContext } from 'react';
import { StatusContext } from '../../context/Status';

// 侧边栏显隐只剩管理员全局层（SidebarModulesAdmin）：个人层已随个人页
// 解散删除，存量个人配置不再读取。
export const DEFAULT_ADMIN_CONFIG = {
  chat: {
    enabled: true,
    playground: true,
  },
  console: {
    enabled: true,
    detail: true,
    token: true,
    log: true,
  },
  admin: {
    enabled: true,
    channel: true,
    models: true,
    setting: true,
    audit: true,
  },
};

const deepClone = (value) => JSON.parse(JSON.stringify(value));

// 白名单 merge：只认默认配置里的区/键，缺键补默认、未知键剔除。
export const mergeAdminConfig = (savedConfig) => {
  const merged = deepClone(DEFAULT_ADMIN_CONFIG);
  if (!savedConfig || typeof savedConfig !== 'object') return merged;

  for (const [sectionKey, sectionConfig] of Object.entries(savedConfig)) {
    if (!sectionConfig || typeof sectionConfig !== 'object') continue;
    if (!merged[sectionKey]) continue;

    Object.keys(merged[sectionKey]).forEach((moduleKey) => {
      if (Object.prototype.hasOwnProperty.call(sectionConfig, moduleKey)) {
        merged[sectionKey][moduleKey] = sectionConfig[moduleKey];
      }
    });
  }

  return merged;
};

export const useSidebar = () => {
  const [statusState] = useContext(StatusContext);

  const adminConfig = useMemo(() => {
    if (statusState?.status?.SidebarModulesAdmin) {
      try {
        const config = JSON.parse(statusState.status.SidebarModulesAdmin);
        return mergeAdminConfig(config);
      } catch (error) {
        return mergeAdminConfig(null);
      }
    }
    return mergeAdminConfig(null);
  }, [statusState?.status?.SidebarModulesAdmin]);

  const finalConfig = useMemo(() => {
    const result = {};
    Object.keys(adminConfig).forEach((sectionKey) => {
      const section = adminConfig[sectionKey];
      result[sectionKey] = { enabled: !!section?.enabled };
      Object.keys(section || {}).forEach((moduleKey) => {
        if (moduleKey === 'enabled') return;
        result[sectionKey][moduleKey] =
          !!section.enabled && !!section[moduleKey];
      });
    });
    return result;
  }, [adminConfig]);

  const isModuleVisible = (sectionKey, moduleKey = null) => {
    if (moduleKey) {
      return finalConfig[sectionKey]?.[moduleKey] === true;
    }
    return finalConfig[sectionKey]?.enabled === true;
  };

  const hasSectionVisibleModules = (sectionKey) => {
    const section = finalConfig[sectionKey];
    if (!section?.enabled) return false;
    return Object.keys(section).some(
      (key) => key !== 'enabled' && section[key] === true,
    );
  };

  const getVisibleModules = (sectionKey) => {
    const section = finalConfig[sectionKey];
    if (!section?.enabled) return [];
    return Object.keys(section).filter(
      (key) => key !== 'enabled' && section[key] === true,
    );
  };

  return {
    loading: false,
    adminConfig,
    finalConfig,
    isModuleVisible,
    hasSectionVisibleModules,
    getVisibleModules,
  };
};
