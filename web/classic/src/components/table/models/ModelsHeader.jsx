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

// 模型列表封面 Card：原样搬自 web/classic/src/pages/Models/index.jsx 的 renderHeader 封面部分。

import React from 'react';
import { Avatar, Card, Tag, Typography } from '@douyinfe/semi-ui';

const { Paragraph } = Typography;

const ModelsHeader = ({ t, filteredModels }) => {
  return (
    <Card
      className='!rounded-2xl shadow-sm border-0'
      cover={
        <div
          className='relative'
          style={{
            backgroundImage:
              "linear-gradient(0deg, rgba(37, 99, 235, 0.82), rgba(37, 99, 235, 0.82)), url('/cover-4.webp')",
            backgroundSize: 'cover',
            backgroundPosition: 'center',
          }}
        >
          <div className='flex items-center justify-between p-4'>
            <div className='min-w-0 flex-1 mr-4'>
              <div className='flex flex-wrap items-center gap-2 mb-2'>
                <h2 className='text-xl font-bold text-white mb-0'>{t('模型列表')}</h2>
                <Tag
                  shape='circle'
                  size='small'
                  style={{ backgroundColor: 'rgba(255,255,255,0.95)' }}
                >
                  {t('共 {{count}} 个模型', { count: filteredModels.length })}
                </Tag>
              </div>
              <Paragraph
                className='text-sm leading-relaxed !mb-0'
                style={{ color: 'rgba(255,255,255,0.9)' }}
                ellipsis={{ rows: 2 }}
              >
                {t('查看所有可用的AI模型供应商，包括众多知名供应商的模型。')}
              </Paragraph>
            </div>
            <div className='w-16 h-16 rounded-2xl bg-white/90 shadow-md flex items-center justify-center'>
              <Avatar size='large'>AI</Avatar>
            </div>
          </div>
        </div>
      }
    />
  );
};

export default ModelsHeader;
