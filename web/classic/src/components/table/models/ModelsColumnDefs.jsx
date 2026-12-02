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

// 模型列表主表列定义：原样搬自 web/classic/src/pages/Models/index.jsx。
// 只 4 列，不做列可见性 / ColumnSelector。

import React from 'react';
import { Button, SplitButtonGroup, Tag, Tooltip, Typography } from '@douyinfe/semi-ui';
import { IconDelete, IconTreeTriangleDown } from '@douyinfe/semi-icons';
import { renderModelTag } from '../../../helpers/render';
import {
  getChannelName,
  getMappingDisplayName,
  getModelTestStatusColor,
  getModelTestStatusText,
  getTestItems,
} from '../../../hooks/models/modelUtils';

const { Text } = Typography;

export const MODEL_COLUMN_KEYS = {
  MODEL_NAME: 'model_name',
  MAPPED: 'mapped',
  CHANNELS: 'channels',
  OPERATE: 'operate',
};

export const renderMappingColumn = (record, t) => {
  const mappings = Array.isArray(record.mappings) ? record.mappings : [];
  if (!record.mapped || mappings.length === 0) return null;

  const groupedMappings = Array.from(
    mappings.reduce((groups, mapping) => {
      const actualModel = mapping.actual_model || mapping.source || '';
      const requestModel = mapping.request_model || mapping.target || '';
      const key = `${mapping.channel_id}-${actualModel}`;
      const current = groups.get(key) || {
        ...mapping,
        actual_model: actualModel,
        request_models: [],
      };
      if (requestModel && !current.request_models.includes(requestModel)) {
        current.request_models.push(requestModel);
      }
      groups.set(key, current);
      return groups;
    }, new Map()).values(),
  );
  const visibleMappings = groupedMappings.slice(0, 3);
  const mappingText = groupedMappings
    .map((mapping) => {
      const channelName = mapping.channel_name || `#${mapping.channel_id}`;
      const actualModel = mapping.actual_model || mapping.source || '';
      const requestModel = (mapping.request_models || []).join(',');
      return `${channelName}: ${t('实际模型')} ${actualModel} -> ${t('请求模型')} ${requestModel}`;
    })
    .join('\n');

  return (
    <Tooltip content={<pre className='whitespace-pre-wrap mb-0'>{mappingText}</pre>}>
      <div className='flex flex-wrap gap-1'>
        {visibleMappings.map((mapping) => (
          <Tag
            key={`${mapping.channel_id}-${mapping.actual_model || mapping.source}`}
            size='small'
            color='blue'
          >
            {(mapping.actual_model || mapping.source) === record.model_name
              ? (mapping.request_models || []).join(',')
              : getMappingDisplayName(mapping, record.model_name)}
          </Tag>
        ))}
        {groupedMappings.length > visibleMappings.length && (
          <Tag size='small' color='blue'>
            +{groupedMappings.length - visibleMappings.length}
          </Tag>
        )}
      </div>
    </Tooltip>
  );
};

export const renderChannelsColumn = (channels, t) => {
  const safeChannels = Array.isArray(channels) ? channels : [];
  if (safeChannels.length === 0) return <Text type='tertiary'>-</Text>;
  const visibleChannels = safeChannels.slice(0, 3);
  const channelText = safeChannels
    .map(
      (channel) =>
        `${getChannelName(channel)} ${getModelTestStatusText(channel.test_status, t)}`,
    )
    .join('\n');
  return (
    <Tooltip content={<pre className='whitespace-pre-wrap mb-0'>{channelText}</pre>}>
      <div className='flex flex-wrap gap-1'>
        {visibleChannels.map((channel) => (
          <Tag
            key={channel.id}
            size='small'
            color={getModelTestStatusColor(channel.test_status)}
          >
            {getChannelName(channel)}
          </Tag>
        ))}
        {safeChannels.length > visibleChannels.length && (
          <Tag size='small'>+{safeChannels.length - visibleChannels.length}</Tag>
        )}
      </div>
    </Tooltip>
  );
};

export const getModelsColumns = ({
  t,
  copyModels,
  batchTestRecord,
  openTestOptions,
  openEditModel,
  confirmDeleteSingleModel,
  testingItemKeys,
  deletingModelRecordKey,
}) => [
  {
    title: t('模型名称'),
    dataIndex: 'model_name',
    width: 300,
    render: (modelName) => (
      <span className='cursor-pointer' onClick={() => copyModels(modelName)}>
        {renderModelTag(modelName, { shape: 'circle' })}
      </span>
    ),
  },
  {
    title: t('模型映射'),
    dataIndex: 'mapped',
    width: 260,
    render: (_, record) => renderMappingColumn(record, t),
  },
  {
    title: t('渠道'),
    dataIndex: 'channels',
    width: 260,
    render: (channels) => renderChannelsColumn(channels, t),
  },
  {
    title: '',
    dataIndex: 'operate',
    width: 260,
    fixed: 'right',
    render: (_, record) => {
      const testing = getTestItems(record).some((item) => testingItemKeys.has(item.key));
      return (
        <div className='flex items-center justify-end gap-2'>
          <SplitButtonGroup aria-label={t('测试选项')}>
            <Button
              type='tertiary'
              size='small'
              loading={testing}
              onClick={() => batchTestRecord(record)}
            >
              {t('测试')}
            </Button>
            <Button
              type='tertiary'
              size='small'
              icon={<IconTreeTriangleDown />}
              onClick={() => openTestOptions(record)}
              aria-label={t('测试选项')}
            />
          </SplitButtonGroup>
          <Button type='tertiary' size='small' onClick={() => openEditModel(record)}>
            {t('编辑')}
          </Button>
          <Button
            type='tertiary'
            size='small'
            theme='borderless'
            danger
            icon={<IconDelete />}
            onClick={() => confirmDeleteSingleModel(record)}
            loading={deletingModelRecordKey === record.model_name}
          >
            {t('删除')}
          </Button>
        </div>
      );
    },
  },
];
