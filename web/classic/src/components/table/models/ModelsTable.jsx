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

// 模型列表主表：原样搬自 web/classic/src/pages/Models/index.jsx。
// 不硬套 CardTable / CardPro（Models 无分页插槽需求）。

import React from 'react';
import { Card, Empty, Spin, Table } from '@douyinfe/semi-ui';
import { getModelsColumns } from './ModelsColumnDefs';

const ModelsTable = (props) => {
  const { t, loading, filteredModels, selectedRowKeys, setSelectedRowKeys } = props;

  return (
    <Spin spinning={loading}>
      <Card className='models-table-card !rounded-2xl shadow-sm'>
        <Table
          columns={getModelsColumns(props)}
          dataSource={filteredModels}
          rowKey='model_name'
          pagination={false}
          scroll={{ x: 'max-content' }}
          rowSelection={{
            selectedRowKeys,
            onChange: (keys) =>
              setSelectedRowKeys(Array.isArray(keys) ? keys : []),
          }}
          empty={<Empty description={t('暂无模型')} />}
        />
      </Card>
    </Spin>
  );
};

export default ModelsTable;
