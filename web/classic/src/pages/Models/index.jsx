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

// 模型列表薄包装（仿 pages/Channel/index.jsx）：只渲染组装组件，无逻辑。
// 注意：组装层内的 .models-layout 自带 margin-top:60px，与外层 mt-[60px]
// 因外边距折叠只计一次 60px，不会双倍偏移。

import React from 'react';
import ModelsTable from '../../components/table/models';

const File = () => {
  return (
    <div className='mt-[60px] px-2'>
      <ModelsTable />
    </div>
  );
};

export default File;
