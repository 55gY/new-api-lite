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

// 模型列表搜索 + 复制 + 刷新：原样搬自 web/classic/src/pages/Models/index.jsx 的 renderHeader 操作行。
// actionsSlot（批量操作下拉）渲染在复制与刷新之间，保持原操作行顺序不变。

import React from 'react';
import { Button, Input } from '@douyinfe/semi-ui';
import { IconCopy, IconRefresh, IconSearch } from '@douyinfe/semi-icons';

const ModelsFilters = ({
  t,
  searchValue,
  setSearchValue,
  channelFilter,
  setChannelFilter,
  selectedRowKeys,
  copyModels,
  fetchModels,
  loading,
  actionsSlot,
}) => {
  return (
    <>
      <Input
        prefix={<IconSearch />}
        placeholder={t('模糊搜索模型名称')}
        value={searchValue}
        onChange={setSearchValue}
        showClear
      />
      <Input
        prefix={<IconSearch />}
        placeholder={t('模糊搜索渠道')}
        value={channelFilter}
        onChange={setChannelFilter}
        showClear
      />
      <Button
        theme='outline'
        type='primary'
        icon={<IconCopy />}
        disabled={selectedRowKeys.length === 0}
        onClick={() => copyModels(selectedRowKeys)}
      >
        {t('复制')}
      </Button>
      {actionsSlot}
      <Button icon={<IconRefresh />} onClick={fetchModels} loading={loading}>
        {t('刷新')}
      </Button>
    </>
  );
};

export default ModelsFilters;
