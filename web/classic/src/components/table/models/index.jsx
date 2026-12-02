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

// 模型列表组装层（仿 components/table/channels/index.jsx）：
// 调一次 useModelsData()，透传给各子件；挂 3 个浮层；
// 渲染顺序：Header → Filters/Actions 行 → Table。

import React from 'react';
import { Layout } from '@douyinfe/semi-ui';
import { useModelsData } from '../../../hooks/models/useModelsData';
import ModelsHeader from './ModelsHeader';
import ModelsFilters from './ModelsFilters';
import ModelsActions from './ModelsActions';
import ModelsTable from './ModelsTable';
import ModelEditSideSheet from './modals/ModelEditSideSheet';
import ModelTestModal from './modals/ModelTestModal';
import BatchMappingModal from './modals/BatchMappingModal';

const { Content } = Layout;

const ModelsTablePage = () => {
  const modelsData = useModelsData();

  return (
    <>
      <Layout className='models-layout'>
        <Content className='models-content p-2 gap-2'>
          <ModelsHeader {...modelsData} />
          <div className='flex flex-col md:flex-row items-stretch md:items-center gap-2'>
            <ModelsFilters
              {...modelsData}
              actionsSlot={<ModelsActions {...modelsData} />}
            />
          </div>
          <ModelsTable {...modelsData} />
        </Content>
      </Layout>

      <ModelEditSideSheet {...modelsData} />
      <ModelTestModal {...modelsData} />
      <BatchMappingModal {...modelsData} />
    </>
  );
};

export default ModelsTablePage;
