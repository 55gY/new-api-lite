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

// 模型列表唯一数据源 hook：原样搬自 web/classic/src/pages/Models/index.jsx。
// 仿 hooks/channels/useChannelsData.jsx 的 return 结构（数据 + UI state + 操作回调全量返回）。
// 保留前端过滤、全量取数；不照搬 channels 的服务端分页签名。
// Modal.confirm 留在 hook 回调内（与 channels 的 manageChannel/batchDeleteChannels 做法一致）。
//
// 返回字段清单（Phase 2 worker 接手用）：
//   数据：models, loading, modelRows, filteredModels, currentEditingModel
//   主表分页：activePage, setActivePage, pageSize, setPageSize,
//     pagedModels（当页切片）, totalModels（筛选后总数）,
//     handlePageChange, handlePageSizeChange
//   搜索/筛选：searchValue, setSearchValue, channelFilter, setChannelFilter
//   行选：selectedRowKeys, setSelectedRowKeys
//   编辑态：editingModelRecord, setEditingModelRecord, mappingInputs, setMappingInputs,
//     savingMappingKeys, updatingStatusKeys, getMappingInputKey, setMappingValue, getEditRows
//   测试弹窗态：testModalRecord, setTestModalRecord, modelSearchKeyword, setModelSearchKeyword,
//     modelTablePage, setModelTablePage, selectedEndpointType, setSelectedEndpointType,
//     isStreamTest, setIsStreamTest, selectedTestItemKeys, setSelectedTestItemKeys,
//     isBatchTesting, setIsBatchTesting, modelTestResults, setModelTestResults,
//     testingItemKeys, setTestingItemKeys, testModalItems, filteredTestModalItems,
//     pagedTestModalItems, selectedFilteredTestItems, endpointTypeOptions, streamToggleDisabled,
//     allSelectingRef, batchTestingRef, getTestItems
//   批量态：batchMappingModalVisible, setBatchMappingModalVisible,
//     batchMappingRequestModel, setBatchMappingRequestModel,
//     batchSettingMapping, setBatchSettingMapping, batchDeleting, setBatchDeleting,
//     deletingModelKeys, deletingModelRecordKey, batchMappingAffectedInfo
//   操作回调：fetchModels, copyModels, saveMapping, updateModelStatus,
//     deleteModelFromChannel, deleteModelFromAllChannels, setRequestModelForAllChannels,
//     confirmDeleteSingleModel, openBatchMappingModal,
//     setRequestModelForAllChannelsForBatch, openBatchDeleteConfirm,
//     testItem, batchTestItems, closeTestModal, batchTestRecord,
//     batchTestSelectedModels, batchTestAllModels, openTestOptions, openEditModel
//   其他：t, isMobile
//
// 纯函数（getModelStatusText/Color、getModelTestStatusText/Color、MODEL_STATUS 等）
// 不经 hook 返回，Phase 2 组件直接从 ./modelUtils import。

import { useEffect, useMemo, useRef, useState } from 'react';
import { Modal } from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import { API, copy, showError, showInfo, showSuccess } from '../../helpers';
import { ITEMS_PER_PAGE, MODEL_TABLE_PAGE_SIZE } from '../../constants';
import { useIsMobile } from '../common/useIsMobile';
import {
  appendResponseInfo,
  getChannelName,
  getEditRows,
  getTestItems,
  joinModelMappingValues,
  normalizeModelDetail,
  parseModelMapping,
} from './modelUtils';

// 批量测试分块并发数：测试接口每次真实调上游，并发太高会撞上游限流 /
// 拖垮服务端；5 与渠道批量测试（useChannelsData.jsx 的 concurrencyLimit）
// 一致，是兼顾速度与安全的起点；调参只改这一处。
const BATCH_TEST_CONCURRENCY = 5;

export const useModelsData = () => {
  const { t } = useTranslation();
  const isMobile = useIsMobile();
  const [models, setModels] = useState([]);
  const [loading, setLoading] = useState(false);
  const [searchValue, setSearchValue] = useState('');
  const [selectedRowKeys, setSelectedRowKeys] = useState([]);
  const [mappingInputs, setMappingInputs] = useState({});
  const [savingMappingKeys, setSavingMappingKeys] = useState(new Set());
  const [editingModelRecord, setEditingModelRecord] = useState(null);
  const [testModalRecord, setTestModalRecord] = useState(null);
  const [modelSearchKeyword, setModelSearchKeyword] = useState('');
  const [modelTablePage, setModelTablePage] = useState(1);
  const [selectedEndpointType, setSelectedEndpointType] = useState('');
  const [isStreamTest, setIsStreamTest] = useState(false);
  const [selectedTestItemKeys, setSelectedTestItemKeys] = useState([]);
  const [isBatchTesting, setIsBatchTesting] = useState(false);
  const [modelTestResults, setModelTestResults] = useState({});
  const [testingItemKeys, setTestingItemKeys] = useState(new Set());
  const [updatingStatusKeys, setUpdatingStatusKeys] = useState(new Set());
  const [deletingModelKeys, setDeletingModelKeys] = useState(new Set());
  const [channelFilter, setChannelFilter] = useState('');
  // 主表前端分页（与渠道管理 ITEMS_PER_PAGE 默认值一致；modelTablePage
  // 只供测试弹窗分页，不复用）。
  const [activePage, setActivePage] = useState(1);
  const [pageSize, setPageSize] = useState(ITEMS_PER_PAGE);
  const [batchMappingModalVisible, setBatchMappingModalVisible] = useState(false);
  const [batchMappingRequestModel, setBatchMappingRequestModel] = useState('');
  const [batchSettingMapping, setBatchSettingMapping] = useState(false);
  const [batchDeleting, setBatchDeleting] = useState(false);
  const [deletingModelRecordKey, setDeletingModelRecordKey] = useState(null);
  const allSelectingRef = useRef(false);
  const batchTestingRef = useRef(false);

  const modelRows = useMemo(() => models.map(normalizeModelDetail), [models]);

  const filteredModels = useMemo(() => {
    const nameKw = searchValue.trim().toLowerCase();
    const channelKw = channelFilter.trim().toLowerCase();
    return modelRows.filter((model) => {
      const matchName = !nameKw || model.model_name.toLowerCase().includes(nameKw);
      const matchChannel = !channelKw
        || model.channels.some((c) => getChannelName(c).toLowerCase().includes(channelKw))
        || model.mappings.some((m) => (m.channel_name || '').toLowerCase().includes(channelKw));
      return matchName && matchChannel;
    });
  }, [modelRows, searchValue, channelFilter]);

  // 筛选/搜索变化时页码回 1。
  useEffect(() => {
    setActivePage(1);
  }, [searchValue, channelFilter]);

  // 筛选后总数与当页切片（前端分页，后端仍全量取数）。
  const totalModels = filteredModels.length;
  const pagedModels = useMemo(() => {
    const start = (activePage - 1) * pageSize;
    return filteredModels.slice(start, start + pageSize);
  }, [filteredModels, activePage, pageSize]);

  // 数据量缩水导致当前页越界时（删除/筛选后）回到最后一页。
  useEffect(() => {
    const maxPage = Math.max(1, Math.ceil(totalModels / pageSize));
    if (activePage > maxPage) {
      setActivePage(maxPage);
    }
  }, [totalModels, pageSize, activePage]);

  const handlePageChange = (page) => {
    setActivePage(page);
  };

  const handlePageSizeChange = (size) => {
    setPageSize(size);
    setActivePage(1);
  };

  const currentEditingModel = useMemo(() => {
    if (!editingModelRecord) return null;
    return (
      modelRows.find((model) => model.model_name === editingModelRecord.model_name) ||
      editingModelRecord
    );
  }, [editingModelRecord, modelRows]);

  const testModalItems = useMemo(
    () => (testModalRecord ? getTestItems(testModalRecord) : []),
    [testModalRecord],
  );

  const filteredTestModalItems = useMemo(() => {
    const keyword = modelSearchKeyword.trim().toLowerCase();
    return testModalItems.filter(
      (item) =>
        !keyword ||
        item.sourceModel.toLowerCase().includes(keyword) ||
        item.requestModel.toLowerCase().includes(keyword) ||
        item.channelName.toLowerCase().includes(keyword) ||
        item.displayModel.toLowerCase().includes(keyword),
    );
  }, [modelSearchKeyword, testModalItems]);

  const pagedTestModalItems = useMemo(() => {
    const start = (modelTablePage - 1) * MODEL_TABLE_PAGE_SIZE;
    return filteredTestModalItems.slice(start, start + MODEL_TABLE_PAGE_SIZE);
  }, [filteredTestModalItems, modelTablePage]);

  const selectedFilteredTestItems = useMemo(() => {
    if (selectedTestItemKeys.length === 0) return filteredTestModalItems;
    const selectedKeySet = new Set(selectedTestItemKeys);
    return filteredTestModalItems.filter((item) => selectedKeySet.has(item.key));
  }, [filteredTestModalItems, selectedTestItemKeys]);

  const fetchModels = async () => {
    setLoading(true);
    try {
      let res = await API.get('/api/channel/models_enabled_details');
      const { success, message, data } = res.data;
      if (!success) {
        showError(message);
        return;
      }
      setModels(Array.isArray(data) ? data : []);
      setSelectedRowKeys([]);
    } catch (error) {
      try {
        const res = await API.get('/api/channel/models_enabled');
        const { success, message, data } = res.data;
        if (!success) {
          showError(message);
          return;
        }
        setModels(Array.isArray(data) ? [...data].sort() : []);
        setSelectedRowKeys([]);
      } catch (fallbackError) {
        showError(fallbackError.message || error.message || t('获取模型列表失败'));
      }
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchModels();
  }, []);

  const copyModels = async (names) => {
    const list = Array.isArray(names) ? names : [names];
    if (list.length === 0) return;
    const ok = await copy(list.join('\n'));
    if (ok) {
      showSuccess(t('已复制到剪贴板'));
    }
  };

  const getMappingInputKey = (row) => `${row.channelId}-${row.actualModel}`;

  const setMappingValue = (row, value) => {
    setMappingInputs((prev) => ({
      ...prev,
      [getMappingInputKey(row)]: value,
    }));
  };

  const saveMapping = async (row, value) => {
    const inputKey = getMappingInputKey(row);
    const nextRequestModels = joinModelMappingValues(value ?? mappingInputs[inputKey] ?? row.requestModels ?? '');
    const currentRequestModels = joinModelMappingValues(row.requestModels ?? '');
    if (savingMappingKeys.has(inputKey) || nextRequestModels === currentRequestModels) {
      return;
    }
    setSavingMappingKeys((prev) => new Set([...prev, inputKey]));
    try {
      const channelRes = await API.get(`/api/channel/${row.channelId}`);
      const { success, message, data } = channelRes.data;
      if (!success) {
        showError(message);
        return;
      }

      const modelMapping = parseModelMapping(data?.model_mapping, t);
      if (modelMapping === null) return;
      const actualModel = String(row.actualModel ?? '').trim();
      if (!actualModel) {
        showError(t('实际模型不能为空'));
        return;
      }
      if (nextRequestModels) {
        modelMapping[actualModel] = nextRequestModels;
      } else {
        delete modelMapping[actualModel];
      }

      const updateRes = await API.put('/api/channel/', {
        id: row.channelId,
        model_mapping: Object.keys(modelMapping).length
          ? JSON.stringify(modelMapping, null, 2)
          : '',
      });
      if (updateRes.data.success) {
        showSuccess(t('保存成功'));
        setMappingInputs((prev) => {
          const next = { ...prev };
          delete next[inputKey];
          return next;
        });
        await fetchModels();
      } else {
        showError(updateRes.data.message);
      }
    } catch (error) {
      showError(error.message || t('保存失败'));
    } finally {
      setSavingMappingKeys((prev) => {
        const next = new Set(prev);
        next.delete(inputKey);
        return next;
      });
    }
  };

  const updateModelStatus = async (row, status) => {
    const inputKey = getMappingInputKey(row);
    setUpdatingStatusKeys((prev) => new Set([...prev, inputKey]));
    try {
      const res = await API.put(`/api/channel/${row.channelId}/abilities`, {
        model: row.actualModel,
        status,
      });
      const { success, message } = res.data;
      if (!success) {
        showError(message);
        return;
      }
      showSuccess(t('操作成功'));
      await fetchModels();
    } catch (error) {
      showError(error.message || t('操作失败'));
    } finally {
      setUpdatingStatusKeys((prev) => {
        const next = new Set(prev);
        next.delete(inputKey);
        return next;
      });
    }
  };

  const deleteModelFromChannel = (row) => {
    const inputKey = getMappingInputKey(row);
    Modal.confirm({
      title: t('删除模型'),
      content: t('确定要从渠道 ${channel} 中删除模型 ${model} 吗？')
        .replace('${channel}', row.channelName)
        .replace('${model}', row.actualModel),
      onOk: async () => {
        setDeletingModelKeys((prev) => new Set([...prev, inputKey]));
        try {
          const res = await API.delete(`/api/channel/${row.channelId}/models`, {
            data: { model: row.actualModel },
          });
          const { success, message } = res.data;
          if (!success) {
            showError(message);
            return;
          }
          showSuccess(t('删除成功'));
          setSelectedTestItemKeys((prev) => prev.filter((key) => key !== row.key));
          setModelTestResults((prev) => {
            const next = { ...prev };
            delete next[row.key];
            return next;
          });
          await fetchModels();
        } catch (error) {
          showError(error.message || t('删除失败'));
        } finally {
          setDeletingModelKeys((prev) => {
            const next = new Set(prev);
            next.delete(inputKey);
            return next;
          });
        }
      },
    });
  };

  const deleteModelFromAllChannels = async (model, opts = {}) => {
    const channels = Array.isArray(model.channels) ? model.channels : [];
    if (channels.length === 0) {
      if (!opts.silent) showError(t('该模型仅作为映射别名存在，无承载渠道'));
      return { successCount: 0, failureCount: 0 };
    }
    const operations = channels
      .map((channel) => ({
        channel_id: channel.id ?? channel.channel_id,
        model_name: model.model_name,
      }))
      .filter((operation) => operation.channel_id && operation.model_name);
    if (operations.length === 0) {
      if (!opts.silent) showError(t('操作失败'));
      return { successCount: 0, failureCount: 0 };
    }
    let successCount = 0;
    let failureCount = 0;
    try {
      const res = await API.post('/api/channel/model/batch-delete', {
        operations,
        delete_mappings: true,
      });
      const { success, message, data } = res.data;
      if (!success) {
        failureCount = operations.length;
        if (!opts.silent) showError(message || t('操作失败'));
      } else {
        const failures = Array.isArray(data?.failures) ? data.failures : [];
        successCount = data?.deleted_count ?? Math.max(operations.length - failures.length, 0);
        failureCount = failures.length;
      }
    } catch {
      failureCount = operations.length;
    }
    if (!opts.silent) {
      if (successCount > 0) showSuccess(t('批量操作完成: {{success}}个成功, {{failed}}个失败').replace('{{success}}', successCount).replace('{{failed}}', failureCount));
      else showError(t('操作失败'));
    }
    await fetchModels();
    return { successCount, failureCount };
  };

  const setRequestModelForAllChannels = async (model, requestModel) => {
    const channels = Array.isArray(model.channels) ? model.channels : [];
    if (channels.length === 0) {
      return { successCount: 0, failureCount: 0 };
    }
    const operations = channels
      .map((channel) => ({
        channel_id: channel.id ?? channel.channel_id,
        actual_model: model.model_name,
        request_model: requestModel,
      }))
      .filter((operation) => operation.channel_id && operation.actual_model);
    if (operations.length === 0) {
      return { successCount: 0, failureCount: 0 };
    }
    try {
      const res = await API.post('/api/channel/model-mapping/batch', { operations });
      const { success, data } = res.data;
      if (!success) {
        return { successCount: 0, failureCount: operations.length };
      }
      const failures = Array.isArray(data?.failures) ? data.failures : [];
      const successCount = requestModel
        ? data?.updated_count ?? Math.max(operations.length - failures.length, 0)
        : data?.deleted_count ?? Math.max(operations.length - failures.length, 0);
      return { successCount, failureCount: failures.length };
    } catch {
      return { successCount: 0, failureCount: operations.length };
    }
  };

  const confirmDeleteSingleModel = (record) => {
    const channels = Array.isArray(record.channels) ? record.channels : [];
    const channelCount = new Set(channels.map((c) => c.id ?? c.channel_id)).size;
    Modal.confirm({
      title: t('删除模型'),
      content: t('确定要删除模型 ${model} 吗？将涉及 ${channelCount} 个渠道')
        .replace('${model}', record.model_name)
        .replace('${channelCount}', channelCount),
      onOk: async () => {
        setDeletingModelRecordKey(record.model_name);
        try {
          await deleteModelFromAllChannels(record);
        } finally {
          setDeletingModelRecordKey(null);
        }
      },
    });
  };

  const openBatchMappingModal = () => {
    if (selectedRowKeys.length === 0) {
      showError(t('请先选择模型！'));
      return;
    }
    setBatchMappingRequestModel('');
    setBatchMappingModalVisible(true);
  };

  const batchMappingAffectedInfo = useMemo(() => {
    const selectedKeySet = new Set(selectedRowKeys);
    const selectedModels = filteredModels.filter((m) => selectedKeySet.has(m.model_name));
    const channelIds = new Set();
    let modelCount = 0;
    for (const m of selectedModels) {
      if (m.channels.length > 0) {
        modelCount++;
        for (const c of m.channels) {
          channelIds.add(c.id ?? c.channel_id);
        }
      }
    }
    return { modelCount, channelCount: channelIds.size, selectedModels };
  }, [selectedRowKeys, filteredModels]);

  const setRequestModelForAllChannelsForBatch = async () => {
    const { selectedModels } = batchMappingAffectedInfo;
    const targets = selectedModels.filter((m) => m.channels.length > 0);
    if (targets.length === 0) {
      showError(t('当前所选模型没有承载渠道'));
      return;
    }
    const requestModel = batchMappingRequestModel.trim();
    Modal.confirm({
      title: t('批量设置模型映射'),
      content: t('确定要将选中的 ${count} 个实际模型批量映设为请求模型 ${target} 吗？')
        .replace('${count}', targets.length)
        .replace('${target}', requestModel),
      onOk: async () => {
        setBatchSettingMapping(true);
        try {
          let totalSuccess = 0;
          let totalFailure = 0;
          for (const model of targets) {
            const { successCount, failureCount } = await setRequestModelForAllChannels(model, requestModel);
            totalSuccess += successCount;
            totalFailure += failureCount;
          }
          if (totalSuccess > 0) {
            showSuccess(t('批量操作完成: {{success}}个成功, {{failed}}个失败').replace('{{success}}', totalSuccess).replace('{{failed}}', totalFailure));
          } else {
            showError(t('操作失败'));
          }
          await fetchModels();
        } finally {
          setBatchSettingMapping(false);
          setBatchMappingModalVisible(false);
        }
      },
    });
  };

  const openBatchDeleteConfirm = () => {
    if (selectedRowKeys.length === 0) {
      showError(t('请先选择模型！'));
      return;
    }
    const selectedKeySet = new Set(selectedRowKeys);
    const selectedModels = filteredModels.filter((m) => selectedKeySet.has(m.model_name));
    const channelIds = new Set();
    for (const m of selectedModels) {
      for (const c of m.channels) {
        channelIds.add(c.id ?? c.channel_id);
      }
    }
    Modal.confirm({
      title: t('批量删除所选模型'),
      content: t('确定要删除选中的 ${count} 个模型吗？将涉及 ${channelCount} 个渠道')
        .replace('${count}', selectedModels.length)
        .replace('${channelCount}', channelIds.size),
      onOk: async () => {
        setBatchDeleting(true);
        try {
          let totalSuccess = 0;
          let totalFailure = 0;
          for (const model of selectedModels) {
            const { successCount, failureCount } = await deleteModelFromAllChannels(model, { silent: true });
            totalSuccess += successCount;
            totalFailure += failureCount;
          }
          if (totalSuccess > 0) {
            showSuccess(t('批量操作完成: {{success}}个成功, {{failed}}个失败').replace('{{success}}', totalSuccess).replace('{{failed}}', totalFailure));
          } else if (totalFailure > 0) {
            showError(t('操作失败'));
          }
          await fetchModels();
        } finally {
          setBatchDeleting(false);
        }
      },
    });
  };

  const endpointTypeOptions = [
    { value: '', label: t('自动检测') },
    { value: 'openai', label: 'OpenAI (/v1/chat/completions)' },
    { value: 'openai-response', label: 'OpenAI Response (/v1/responses)' },
    {
      value: 'openai-response-compact',
      label: 'OpenAI Response Compaction (/v1/responses/compact)',
    },
    { value: 'anthropic', label: 'Anthropic (/v1/messages)' },
    { value: 'gemini', label: 'Gemini (/v1beta/models/{model}:generateContent)' },
    { value: 'jina-rerank', label: 'Jina Rerank (/v1/rerank)' },
    { value: 'image-generation', label: t('图像生成') + ' (/v1/images/generations)' },
    { value: 'embeddings', label: 'Embeddings (/v1/embeddings)' },
  ];

  const streamToggleDisabled = [
    'embeddings',
    'image-generation',
    'jina-rerank',
    'openai-response-compact',
  ].includes(selectedEndpointType);

  useEffect(() => {
    if (streamToggleDisabled && isStreamTest) {
      setIsStreamTest(false);
    }
  }, [streamToggleDisabled, isStreamTest]);

  const testItem = async (
    item,
    endpointType = selectedEndpointType,
    stream = isStreamTest,
  ) => {
    const testKey = item.key;
    setTestingItemKeys((prev) => new Set([...prev, testKey]));
    try {
      const testModel = item.displayModel || item.targetModel || item.sourceModel;
      const params = new URLSearchParams({ model: testModel });
      if (endpointType) params.set('endpoint_type', endpointType);
      if (stream) params.set('stream', 'true');
      const url = `/api/channel/test/${item.channelId}?${params.toString()}`;
      const res = await API.get(url);
      const { success, message, time, error_code, response } = res.data;
      setModelTestResults((prev) => ({
        ...prev,
        [testKey]: {
          success,
          message,
          time: time || 0,
          errorCode: error_code || null,
          response: response || '',
        },
      }));
      if (success) {
        showInfo(
          appendResponseInfo(
            t('通道 ${name} 测试成功，模型 ${model} 耗时 ${time.toFixed(2)} 秒。')
              .replace('${name}', item.channelName)
              .replace('${model}', testModel)
              .replace('${time.toFixed(2)}', (time || 0).toFixed(2)),
            response,
            t,
          ),
        );
      } else {
        showError(message);
      }
    } catch (error) {
      setModelTestResults((prev) => ({
        ...prev,
        [testKey]: {
          success: false,
          message: error.message || t('网络错误'),
          time: 0,
          errorCode: null,
          response: '',
        },
      }));
      showError(error.message || t('测试失败'));
    } finally {
      setTestingItemKeys((prev) => {
        const next = new Set(prev);
        next.delete(testKey);
        return next;
      });
      await fetchModels();
    }
  };

  const batchTestItems = async (items) => {
    if (items.length === 0) {
      showError(t('当前模型暂无可测试渠道'));
      return;
    }
    batchTestingRef.current = true;
    setIsBatchTesting(true);
    // 渠道感知调度：跨渠道最多 BATCH_TEST_CONCURRENCY 并发，同一渠道同时
    // 只测一个模型，避免同渠道并发触发限流误判测试失败；某项完成后从队列
    // 里补进渠道空闲的待测项。testItem 本身 try/catch 且随完成实时写
    // modelTestResults，单项失败不中断其他项；testItem 的 finally 里仍有
    // fetchModels()（幂等读刷新，并发下重叠调用无害，保持原样）。
    const queue = [...items];
    const busyChannels = new Set();
    const inFlight = new Set();
    const startNext = () => {
      // 停止标志置 false 后不再领新任务，在途的跑完即停。
      while (batchTestingRef.current && inFlight.size < BATCH_TEST_CONCURRENCY) {
        const idx = queue.findIndex((item) => !busyChannels.has(item.channelId));
        if (idx === -1) break;
        const [item] = queue.splice(idx, 1);
        busyChannels.add(item.channelId);
        const task = (async () => {
          try {
            await testItem(item, selectedEndpointType, isStreamTest);
          } finally {
            busyChannels.delete(item.channelId);
            inFlight.delete(task);
            startNext();
          }
        })();
        inFlight.add(task);
      }
    };
    startNext();
    while (inFlight.size > 0) {
      await Promise.allSettled([...inFlight]);
    }
    batchTestingRef.current = false;
    setIsBatchTesting(false);
    await fetchModels();
  };

  const closeTestModal = () => {
    if (isBatchTesting) {
      batchTestingRef.current = false;
      setIsBatchTesting(false);
      showInfo(t('已停止批量测试'));
    }
    setTestModalRecord(null);
  };

  const batchTestRecord = async (record) => {
    const items = getTestItems(record);
    await batchTestItems(items);
  };

  // 批量测试公共路径：models 在调用时已快照（所选版取 filteredModels 与
  // selectedRowKeys 的交集，全部版取 filteredModels），此处立即展成 items
  // 并闭包进 Modal.confirm 的 onOk；此后搜索/筛选变化不干扰进行中的测试。
  const batchTestModels = (models, titleKey, contentKey) => {
    const items = models.flatMap((model) => getTestItems(model));
    if (items.length === 0) {
      showError(t('当前模型暂无可测试渠道'));
      return;
    }
    Modal.confirm({
      title: t(titleKey),
      content: t(contentKey).replace('${count}', models.length),
      onOk: () => batchTestItems(items),
    });
  };

  const batchTestSelectedModels = () => {
    if (selectedRowKeys.length === 0) {
      showError(t('请先选择模型！'));
      return;
    }
    const selectedKeySet = new Set(selectedRowKeys);
    const selectedModels = filteredModels.filter((model) =>
      selectedKeySet.has(model.model_name),
    );
    batchTestModels(selectedModels, '测试所选模型', '确定要测试选中的 ${count} 个模型吗？');
  };

  // 测当前筛选后的全部模型（filteredModels，即表格里看得见的那些，
  // 含搜索/筛选条件）；不要求先选中行。
  const batchTestAllModels = () => {
    batchTestModels(
      filteredModels,
      '测试全部模型',
      '确定要测试当前筛选结果中的 ${count} 个模型吗？',
    );
  };

  const openTestOptions = (record) => {
    const items = getTestItems(record);
    if (items.length === 0) {
      showError(t('当前模型暂无可测试渠道'));
      return;
    }
    setModelSearchKeyword('');
    setModelTablePage(1);
    setSelectedEndpointType('');
    setIsStreamTest(false);
    setSelectedTestItemKeys([]);
    setTestModalRecord(record);
  };

  const openEditModel = (record) => setEditingModelRecord(record);

  return {
    // 数据
    models,
    loading,
    modelRows,
    filteredModels,
    currentEditingModel,

    // 主表分页
    activePage,
    setActivePage,
    pageSize,
    setPageSize,
    pagedModels,
    totalModels,
    handlePageChange,
    handlePageSizeChange,

    // 搜索 / 筛选
    searchValue,
    setSearchValue,
    channelFilter,
    setChannelFilter,

    // 行选
    selectedRowKeys,
    setSelectedRowKeys,

    // 编辑态
    editingModelRecord,
    setEditingModelRecord,
    mappingInputs,
    setMappingInputs,
    savingMappingKeys,
    updatingStatusKeys,
    getMappingInputKey,
    setMappingValue,
    getEditRows,

    // 测试弹窗态
    testModalRecord,
    setTestModalRecord,
    modelSearchKeyword,
    setModelSearchKeyword,
    modelTablePage,
    setModelTablePage,
    selectedEndpointType,
    setSelectedEndpointType,
    isStreamTest,
    setIsStreamTest,
    selectedTestItemKeys,
    setSelectedTestItemKeys,
    isBatchTesting,
    setIsBatchTesting,
    modelTestResults,
    setModelTestResults,
    testingItemKeys,
    setTestingItemKeys,
    testModalItems,
    filteredTestModalItems,
    pagedTestModalItems,
    selectedFilteredTestItems,
    endpointTypeOptions,
    streamToggleDisabled,
    allSelectingRef,
    batchTestingRef,
    getTestItems,

    // 批量态
    batchMappingModalVisible,
    setBatchMappingModalVisible,
    batchMappingRequestModel,
    setBatchMappingRequestModel,
    batchSettingMapping,
    setBatchSettingMapping,
    batchDeleting,
    setBatchDeleting,
    deletingModelKeys,
    deletingModelRecordKey,
    batchMappingAffectedInfo,

    // 操作回调
    fetchModels,
    copyModels,
    saveMapping,
    updateModelStatus,
    deleteModelFromChannel,
    deleteModelFromAllChannels,
    setRequestModelForAllChannels,
    confirmDeleteSingleModel,
    openBatchMappingModal,
    setRequestModelForAllChannelsForBatch,
    openBatchDeleteConfirm,
    testItem,
    batchTestItems,
    closeTestModal,
    batchTestRecord,
    batchTestSelectedModels,
    batchTestAllModels,
    openTestOptions,
    openEditModel,

    // 其他
    t,
    isMobile,
  };
};
