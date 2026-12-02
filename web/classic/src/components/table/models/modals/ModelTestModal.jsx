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

// 模型测试 Modal：原样搬自 web/classic/src/pages/Models/index.jsx。
// 注意：与 components/table/channels/modals/ModelTestModal.jsx 同名但语义不同
// （channels 是单渠道多模型，这里是单模型多渠道 / 多映射），绝不合并两者。
// 分页 MODEL_TABLE_PAGE_SIZE=10、当前页全选 allSelectingRef 原样保留。

import React from 'react';
import {
  Banner,
  Button,
  Input,
  Modal,
  Select,
  Switch,
  Table,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import { IconInfoCircle, IconSearch } from '@douyinfe/semi-icons';
import { MODEL_TABLE_PAGE_SIZE } from '../../../../constants';
import {
  getModelStatusColor,
  getModelStatusText,
} from '../../../../hooks/models/modelUtils';

const { Text } = Typography;

const ModelTestModal = (props) => {
  const {
    t,
    isMobile,
    testModalRecord,
    closeTestModal,
    isBatchTesting,
    batchTestItems,
    selectedFilteredTestItems,
    testModalItems,
    selectedEndpointType,
    setSelectedEndpointType,
    endpointTypeOptions,
    isStreamTest,
    setIsStreamTest,
    streamToggleDisabled,
    modelSearchKeyword,
    setModelSearchKeyword,
    setModelTablePage,
    setSelectedTestItemKeys,
    pagedTestModalItems,
    filteredTestModalItems,
    selectedTestItemKeys,
    testingItemKeys,
    modelTestResults,
    testItem,
    deletingModelKeys,
    deleteModelFromChannel,
    getMappingInputKey,
    allSelectingRef,
    modelTablePage,
  } = props;

  const renderModelStatus = (status) => (
    <Tag color={getModelStatusColor(status)} shape='circle'>
      {getModelStatusText(status, t)}
    </Tag>
  );

  const renderTestStatus = (item) => {
    if (testingItemKeys.has(item.key)) {
      return (
        <Tag color='blue' shape='circle'>
          {t('测试中')}
        </Tag>
      );
    }
    const result = modelTestResults[item.key];
    if (!result) {
      return (
        <Tag color='grey' shape='circle'>
          {t('未开始')}
        </Tag>
      );
    }
    return (
      <div className='flex flex-col gap-1'>
        <div className='flex items-center gap-2'>
          <Tag color={result.success ? 'green' : 'red'} shape='circle'>
            {result.success ? t('成功') : t('失败')}
          </Tag>
          {result.success && (
            <Text type='tertiary'>
              {t('请求时长: ${time}s').replace('${time}', result.time.toFixed(2))}
            </Text>
          )}
        </div>
        {!result.success && result.message && (
          <Text type='danger' size='small' className='break-all'>
            {result.message}
          </Text>
        )}
        {result.success && result.response && (
          <Text type='tertiary' size='small' className='break-all'>
            {t('返回信息')}：{result.response}
          </Text>
        )}
      </div>
    );
  };

  return (
    <Modal
      title={
        testModalRecord ? (
          <div className='flex flex-col gap-2 w-full'>
            <div className='flex items-center gap-2'>
              <Text strong className='!text-[var(--semi-color-text-0)] !text-base'>
                {testModalItems[0]?.displayModel || testModalRecord.model_name} {t('测试')}
              </Text>
              <Text type='tertiary' size='small'>
                {t('共')} {testModalItems.length} {t('个模型')}
              </Text>
            </div>
          </div>
        ) : null
      }
      visible={Boolean(testModalRecord)}
      onCancel={closeTestModal}
      footer={
        <div className='flex justify-end gap-2'>
          <Button
            type={isBatchTesting ? 'danger' : 'tertiary'}
            onClick={closeTestModal}
          >
            {isBatchTesting ? t('停止测试') : t('取消')}
          </Button>
          <Button
            onClick={() => batchTestItems(selectedFilteredTestItems)}
            loading={isBatchTesting}
            disabled={isBatchTesting}
          >
            {isBatchTesting
              ? t('测试中...')
              : t('批量测试${count}个模型').replace(
                  '${count}',
                  selectedFilteredTestItems.length,
                )}
          </Button>
        </div>
      }
      maskClosable={!isBatchTesting}
      size={isMobile ? 'full-width' : 'large'}
      className='!rounded-lg'
    >
      {testModalRecord && (
        <div className='model-test-scroll'>
          <div className='flex flex-col sm:flex-row sm:items-center gap-2 w-full mb-2'>
            <div className='flex items-center gap-2 flex-1 min-w-0'>
              <Text strong className='shrink-0'>
                {t('端点类型')}:
              </Text>
              <Select
                value={selectedEndpointType}
                onChange={setSelectedEndpointType}
                optionList={endpointTypeOptions}
                className='!w-full min-w-0'
                placeholder={t('选择端点类型')}
              />
            </div>
            <div className='flex items-center justify-between sm:justify-end gap-2 shrink-0'>
              <Text strong className='shrink-0'>
                {t('流式')}:
              </Text>
              <Switch
                checked={isStreamTest}
                onChange={setIsStreamTest}
                size='small'
                disabled={streamToggleDisabled}
                aria-label={t('流式')}
              />
            </div>
          </div>

          <Banner
            type='info'
            closeIcon={null}
            icon={<IconInfoCircle />}
            className='!rounded-lg mb-2'
            description={t(
              '说明：可切换流式或非流式请求；若渠道不支持当前测试方式，可能出现测试失败，请以实际使用为准。',
            )}
          />

          <Input
            placeholder={t('搜索模型...')}
            value={modelSearchKeyword}
            onChange={(value) => {
              setModelSearchKeyword(value);
              setModelTablePage(1);
              setSelectedTestItemKeys([]);
            }}
            className='!w-full mb-2'
            prefix={<IconSearch />}
            showClear
          />

          <Table
            columns={[
              {
                title: t('模型名称'),
                dataIndex: 'sourceModel',
                render: (_, item) => (
                  <div className='flex flex-col gap-1'>
                    <Text strong>{item.displayModel || item.sourceModel}</Text>
                    {item.mapped && item.requestModel ? (
                      <Text type='tertiary' size='small'>
                        {t('调用模型')}: {item.requestModel}
                      </Text>
                    ) : null}
                  </div>
                ),
              },
              {
                title: t('所属渠道'),
                dataIndex: 'channelName',
                render: (channelName, item) => `${channelName} (#${item.channelId})`,
              },
              {
                title: t('模型状态'),
                dataIndex: 'modelStatus',
                render: (_, item) => renderModelStatus(item.status),
              },
              {
                title: t('测试状态'),
                dataIndex: 'testStatus',
                render: (_, item) => renderTestStatus(item),
              },
              {
                title: t('操作'),
                dataIndex: 'operate',
                width: 160,
                render: (_, item) => (
                  <div className='flex items-center gap-2'>
                    <Button
                      type='tertiary'
                      size='small'
                      loading={testingItemKeys.has(item.key)}
                      onClick={() => testItem(item)}
                    >
                      {t('测试')}
                    </Button>
                    <Button
                      type='danger'
                      theme='light'
                      size='small'
                      loading={deletingModelKeys.has(getMappingInputKey(item))}
                      disabled={testingItemKeys.has(item.key) || isBatchTesting}
                      onClick={() => deleteModelFromChannel(item)}
                    >
                      {t('删除')}
                    </Button>
                  </div>
                ),
              },
            ]}
            dataSource={pagedTestModalItems}
            rowKey='key'
            rowSelection={{
              selectedRowKeys: selectedTestItemKeys,
              onChange: (keys) => {
                if (allSelectingRef.current) {
                  allSelectingRef.current = false;
                  return;
                }
                setSelectedTestItemKeys(keys);
              },
              onSelectAll: (checked) => {
                allSelectingRef.current = true;
                const pagedKeys = pagedTestModalItems.map((item) => item.key);
                if (checked) {
                  setSelectedTestItemKeys((prev) =>
                    Array.from(new Set([...prev, ...pagedKeys])),
                  );
                } else {
                  setSelectedTestItemKeys((prev) =>
                    prev.filter((key) => !pagedKeys.includes(key)),
                  );
                }
              },
            }}
            pagination={{
              currentPage: modelTablePage,
              pageSize: MODEL_TABLE_PAGE_SIZE,
              total: filteredTestModalItems.length,
              showSizeChanger: false,
              onPageChange: (page) => setModelTablePage(page),
            }}
          />
        </div>
      )}
    </Modal>
  );
};

export default ModelTestModal;
