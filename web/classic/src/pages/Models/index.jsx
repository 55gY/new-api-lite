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
// 组装层为 CardPro 卡片，顶部偏移只靠外层 mt-[60px]。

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
