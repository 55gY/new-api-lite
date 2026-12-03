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

// 模型列表批量操作下拉：原样搬自 web/classic/src/pages/Models/index.jsx 的 renderHeader 操作行。

import React from 'react';
import { Button, Dropdown } from '@douyinfe/semi-ui';

const ModelsActions = ({
  t,
  selectedRowKeys,
  batchTestSelectedModels,
  batchTestAllModels,
  openBatchMappingModal,
  openBatchDeleteConfirm,
  batchSettingMapping,
  batchDeleting,
  isBatchTesting,
}) => {
  return (
    <Dropdown
      trigger='click'
      position='bottomRight'
      render={
        <Dropdown.Menu>
          <Dropdown.Item onClick={batchTestSelectedModels} disabled={selectedRowKeys.length === 0}>
            {t('测试所选模型')}
          </Dropdown.Item>
          <Dropdown.Item onClick={batchTestAllModels}>
            {t('测试全部模型')}
          </Dropdown.Item>
          <Dropdown.Item onClick={openBatchMappingModal} disabled={selectedRowKeys.length === 0 || batchSettingMapping}>
            {t('批量设置模型映射')}
          </Dropdown.Item>
          <Dropdown.Item type='danger' onClick={openBatchDeleteConfirm} disabled={selectedRowKeys.length === 0 || batchDeleting}>
            {t('批量删除所选模型')}
          </Dropdown.Item>
        </Dropdown.Menu>
      }
    >
      <Button disabled={isBatchTesting || batchDeleting} loading={isBatchTesting || batchDeleting}>
        {t('批量操作')}
      </Button>
    </Dropdown>
  );
};

export default ModelsActions;
