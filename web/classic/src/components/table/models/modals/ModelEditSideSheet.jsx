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

// 模型编辑 SideSheet：原样搬自 web/classic/src/pages/Models/index.jsx。
// 保持 SideSheet，不改成 Modal；renderEditTable 放本文件内。

import React from 'react';
import {
  Button,
  Card,
  Empty,
  Input,
  SideSheet,
  Table,
  Tag,
  Tooltip,
  Typography,
} from '@douyinfe/semi-ui';
import { IconClose } from '@douyinfe/semi-icons';
import { renderModelTag } from '../../../../helpers/render';
import {
  MODEL_STATUS,
  getModelStatusColor,
  getModelStatusText,
  getModelTestStatusColor,
  getModelTestStatusText,
} from '../../../../hooks/models/modelUtils';
import { renderChannelsColumn, renderMappingColumn } from '../ModelsColumnDefs';

const { Text, Title } = Typography;

const ModelEditSideSheet = (props) => {
  const {
    t,
    isMobile,
    currentEditingModel,
    setEditingModelRecord,
    mappingInputs,
    savingMappingKeys,
    updatingStatusKeys,
    getMappingInputKey,
    setMappingValue,
    saveMapping,
    updateModelStatus,
    getEditRows,
  } = props;

  const renderPersistedTestStatus = (row) => {
    const statusText = getModelTestStatusText(row.testStatus, t);
    const lines = [statusText];
    if (row.testTime) {
      lines.push(`${t('测试时间')}：${new Date(row.testTime * 1000).toLocaleString()}`);
    }
    if (row.responseTime) {
      lines.push(`${t('请求时长: ${time}s').replace('${time}', (row.responseTime / 1000).toFixed(2))}`);
    }
    if (row.testError) {
      lines.push(`${t('错误信息')}：${row.testError}`);
    }
    if (row.testResponse) {
      lines.push(`${t('返回信息')}：${row.testResponse}`);
    }
    return (
      <Tooltip content={<pre className='whitespace-pre-wrap mb-0'>{lines.join('\n')}</pre>}>
        <Tag color={getModelTestStatusColor(row.testStatus)} shape='circle'>
          {statusText}
        </Tag>
      </Tooltip>
    );
  };

  const renderModelStatus = (status) => (
    <Tag color={getModelStatusColor(status)} shape='circle'>
      {getModelStatusText(status, t)}
    </Tag>
  );

  const renderEditTable = (record) => {
    const editRows = getEditRows(record);
    if (editRows.length === 0) {
      return <Empty description={t('当前模型暂无可编辑渠道')} />;
    }

    return (
      <div className='models-edit-panel'>
        <Table
          size='small'
          pagination={false}
          rowKey='key'
          dataSource={editRows}
          scroll={{ x: 830 }}
          columns={[
            {
              title: t('实际模型'),
              dataIndex: 'actualModel',
              width: 150,
              render: (actualModel) => (
                <Text strong ellipsis={{ showTooltip: true }} className='models-edit-table-text'>
                  {actualModel}
                </Text>
              ),
            },
            {
              title: t('所属渠道'),
              dataIndex: 'channelName',
              width: 150,
              render: (channelName, row) => (
                <Text ellipsis={{ showTooltip: true }} className='models-edit-table-text'>
                  {`${channelName} (#${row.channelId})`}
                </Text>
              ),
            },
            {
              title: t('请求模型1,请求模型2'),
              dataIndex: 'requestModels',
              width: 190,
              render: (requestModels, row) => (
                <Input
                  className='models-edit-mapping-input'
                  placeholder={t('留空则不设置模型映射，多个请求模型用英文逗号分隔')}
                  value={mappingInputs[getMappingInputKey(row)] ?? requestModels}
                  onChange={(value) => setMappingValue(row, value)}
                  onBlur={(e) => saveMapping(row, e.target.value)}
                  disabled={savingMappingKeys.has(getMappingInputKey(row))}
                />
              ),
            },
            {
              title: t('模型状态'),
              dataIndex: 'status',
              width: 120,
              render: renderModelStatus,
            },
            {
              title: t('测试状态'),
              dataIndex: 'testStatus',
              width: 120,
              render: (_, row) => renderPersistedTestStatus(row),
            },
            {
              title: '',
              dataIndex: 'operate',
              width: 100,
              render: (_, row) => {
                const inputKey = getMappingInputKey(row);
                const nextStatus = row.status === MODEL_STATUS.disabled
                  ? MODEL_STATUS.enabled
                  : MODEL_STATUS.disabled;
                return (
                  <div className='flex items-center gap-2'>
                    <Button
                      size='small'
                      type='tertiary'
                      loading={updatingStatusKeys.has(inputKey)}
                      onClick={() => updateModelStatus(row, nextStatus)}
                    >
                      {nextStatus === MODEL_STATUS.enabled ? t('启用') : t('禁用')}
                    </Button>
                  </div>
                );
              },
            },
          ]}
        />
      </div>
    );
  };

  return (
    <SideSheet
      placement='right'
      title={
        <div className='flex items-center justify-between w-full'>
          <div className='flex items-center gap-2 min-w-0'>
            <Tag color='blue' shape='circle'>
              {t('编辑')}
            </Tag>
            <Title heading={4} className='m-0 truncate'>
              {currentEditingModel?.model_name || t('模型详细信息')}
            </Title>
          </div>
        </div>
      }
      bodyStyle={{ padding: 0 }}
      visible={Boolean(currentEditingModel)}
      width={isMobile ? '100%' : 600}
      footer={
        <div className='flex justify-end items-center gap-2'>
          <Button
            theme='light'
            type='primary'
            icon={<IconClose />}
            onClick={() => setEditingModelRecord(null)}
          >
            {t('取消')}
          </Button>
        </div>
      }
      closeIcon={null}
      onCancel={() => setEditingModelRecord(null)}
    >
      {currentEditingModel && (
        <div className='models-edit-sidesheet p-4 flex flex-col gap-4'>
          <Card className='!rounded-xl'>
            <div className='flex flex-col gap-3'>
              <div>
                <Text type='tertiary'>{t('模型名称')}</Text>
                <div className='mt-1'>
                  {renderModelTag(currentEditingModel.model_name, { shape: 'circle' })}
                </div>
              </div>
              <div>
                <Text type='tertiary'>{t('模型映射')}</Text>
                <div className='mt-1'>
                  {renderMappingColumn(currentEditingModel, t) || <Text type='tertiary'>-</Text>}
                </div>
              </div>
              <div>
                <Text type='tertiary'>{t('渠道')}</Text>
                <div className='mt-1'>
                  {renderChannelsColumn(currentEditingModel.channels, t)}
                </div>
              </div>
            </div>
          </Card>
          <Card className='!rounded-xl' title={t('模型详细信息')}>
            {renderEditTable(currentEditingModel)}
          </Card>
        </div>
      )}
    </SideSheet>
  );
};

export default ModelEditSideSheet;
